// Package api exposes the shared board service through versioned HTTP routes.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
)

const prefix = "/api/v1"

type server struct {
	service *board.Service
}

type request struct {
	http.ResponseWriter
	*http.Request
	cred board.Credential
	id   int64
}

func Mount(mux *http.ServeMux, service *board.Service) {
	MountWithRootRedirect(mux, service, true, config.ThemePreference{}, TaskBoards{}, "")
}

// MountWithRootRedirect mounts the API and Decide. Validate tasks first.
func MountWithRootRedirect(mux *http.ServeMux, service *board.Service, redirectRoot bool, appearance config.ThemePreference, tasks TaskBoards, localFilesBaseURL string) {
	s := server{service}
	mountDecide(mux, appearance, tasks, localFilesBaseURL)
	if redirectRoot {
		mux.HandleFunc("GET /{$}", redirectToDecide)
	}
	route := func(pattern string, id string, browser bool, h func(request)) {
		method, path, _ := strings.Cut(pattern, " ")
		mux.HandleFunc(method+" "+prefix+path, s.endpoint(id, browser, h))
	}
	route("GET /boards", "", true, s.listBoards)
	route("POST /boards", "", false, s.createBoard)
	route("POST /boards/resolve", "", false, s.resolveBoard)
	route("POST /boards/counts", "", true, s.boardCounts)
	route("PUT /boards/selection", "", false, s.selectBoard)
	route("GET /boards/{board}", "board", true, s.getBoard)
	route("PATCH /boards/{board}", "board", false, s.updateBoard)
	route("POST /boards/{board}/archive", "board", true, s.archiveBoard)
	route("POST /boards/{board}/unarchive", "board", true, s.unarchiveBoard)
	route("GET /boards/{board}/settings", "board", false, s.boardSettings)
	route("PATCH /boards/{board}/settings", "board", false, s.setBoardKinds)
	route("PUT /boards/{board}/members/{principal}", "board", false, s.setMembership)
	route("GET /boards/{board}/kinds", "board", true, s.kinds)
	route("POST /kinds", "", false, s.publishKind)
	route("GET /boards/{board}/items", "board", true, s.listItems)
	route("POST /boards/{board}/items", "board", false, s.postItem)
	route("POST /boards/{board}/responses", "board", true, s.respond)
	route("PUT /boards/{board}/items/{item}/reply-attachments/{attachment}", "board", true, s.stageReplyImage)
	route("GET /boards/{board}/receipts/{principal}/{action}/attachments/{attachment}", "board", true, s.replyImage)
	route("GET /boards/{board}/receipts/{action}", "board", true, s.receipt)
	route("GET /items/{item}", "item", true, s.getItem)
	route("PATCH /items/{item}", "item", true, s.updateItem)
	route("PATCH /items/{item}/attention", "item", true, s.setAttention)
	route("GET /items/{item}/change", "item", true, s.itemChange)
	route("GET /items/{item}/kind", "item", true, s.itemKind)
	route("POST /items/{item}/migration", "item", false, s.migrateItem)
	route("GET /events", "", true, s.events)
	route("GET /events/head", "", true, s.eventsHead)
	route("POST /items/import", "", false, s.importItems)
	route("GET /search", "", true, s.search)
	route("GET /inbox", "", false, s.inbox)
	route("POST /inbox/ack", "", false, s.ackInbox)
	route("POST /inbox/wake-claim", "", false, s.wakeClaim)
	route("POST /agent-sessions", "", false, s.agentSession)
	route("POST /human-tickets", "", false, s.humanTicket)
	mux.HandleFunc("POST "+prefix+"/human-sessions", s.exchangeTicket)
	mux.HandleFunc("GET "+prefix+"/human-sessions/current", s.currentSession)
}

func (s server) endpoint(id string, browser bool, h func(request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		noStore(w)
		var cred board.Credential
		if raw := r.Header.Get("Authorization"); raw != "" {
			scheme, token, ok := strings.Cut(raw, " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
				fail(w, board.ErrUnauthenticated)
				return
			}
			cred = board.Bearer(token)
		} else if browser {
			var err error
			cred, err = s.browserCredential(r)
			if err != nil {
				fail(w, err)
				return
			}
		} else {
			fail(w, board.ErrUnauthenticated)
			return
		}
		var number int64
		if id != "" {
			var err error
			number, err = strconv.ParseInt(r.PathValue(id), 10, 64)
			if err != nil || number <= 0 {
				fail(w, board.ErrInvalid)
				return
			}
		}
		h(request{w, r, cred, number})
	}
}

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func jsonResponse(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func reply(w http.ResponseWriter, status int, value any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	jsonResponse(w, status, value)
}

func fail(w http.ResponseWriter, err error) {
	status, code, message := http.StatusInternalServerError, "internal", "internal server error"
	switch {
	case errors.Is(err, board.ErrUnauthenticated):
		status, code, message = http.StatusUnauthorized, "unauthenticated", board.ErrUnauthenticated.Error()
		w.Header().Set("WWW-Authenticate", "Bearer")
	case errors.Is(err, board.ErrForbidden):
		status, code, message = http.StatusForbidden, "forbidden", board.ErrForbidden.Error()
	case errors.Is(err, board.ErrInvalid):
		status, code, message = http.StatusBadRequest, "invalid", err.Error()
	case errors.Is(err, board.ErrNotFound):
		status, code, message = http.StatusNotFound, "not_found", board.ErrNotFound.Error()
	case errors.Is(err, board.ErrConflict):
		status, code, message = http.StatusConflict, "conflict", err.Error()
	case errors.Is(err, board.ErrClosed):
		status, code, message = http.StatusConflict, "closed", board.ErrClosed.Error()
	}
	jsonResponse(w, status, struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{code, message})
}

func readJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	reader := http.MaxBytesReader(w, r.Body, 2<<20)
	defer reader.Close()
	decoder := json.NewDecoder(reader)
	var object json.RawMessage
	if err := decoder.Decode(&object); err != nil || len(object) == 0 || object[0] != '{' || decoder.Decode(new(json.RawMessage)) != io.EOF {
		fail(w, board.ErrInvalid)
		return false
	}
	decoder = json.NewDecoder(bytes.NewReader(object))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		fail(w, board.ErrInvalid)
		return false
	}
	return true
}

func (r request) read(out any) bool { return readJSON(r.ResponseWriter, r.Request, out) }

type query struct {
	values  map[string][]string
	invalid bool
}

func (r request) query() *query {
	values, err := url.ParseQuery(r.URL.RawQuery)
	return &query{values: values, invalid: err != nil}
}

func (q *query) get(name string) string {
	values := q.values[name]
	if len(values) > 1 {
		q.invalid = true
	}
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (q *query) number(name string, fallback, min, max int64) int64 {
	raw := q.get(name)
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	q.invalid = q.invalid || err != nil || value < min || value > max
	return value
}

func (q *query) flag(name string) bool {
	raw := q.get(name)
	q.invalid = q.invalid || raw != "" && raw != "true" && raw != "false"
	return raw == "true"
}

func (q *query) valid(w http.ResponseWriter) bool {
	if q.invalid {
		fail(w, board.ErrInvalid)
	}
	return !q.invalid
}
