package api

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/theme"
)

const sessionCookie = "board_review"
const decidePath = "/decide"
const settingsLink = `<a class="btn ghost icon-btn settings-link" id="settings-link" href="/settings" aria-label="Settings" title="Settings">⚙</a>`

//go:embed static/*
var decideAssets embed.FS

type pageAsset struct{ path, file, contentType string }

// TaskBoards lets an embedding host group its task boards in Decide. Kind
// is the host's task kind. A board belongs to the Tasks group when its
// external key is ExternalKeyPrefix followed by a positive integer without
// leading zeros. The zero value disables task boards.
type TaskBoards struct {
	Kind              string
	ExternalKeyPrefix string
}

// Validate checks a configured value. Both fields are required.
func (t TaskBoards) Validate() error {
	if !board.ValidCustomKindKey(t.Kind) {
		return fmt.Errorf("%w: TaskBoards.Kind %q must be a namespaced custom kind key such as \"host/task\"", board.ErrInvalid, t.Kind)
	}
	if !validTaskKeyPrefix(t.ExternalKeyPrefix) {
		return fmt.Errorf("%w: TaskBoards.ExternalKeyPrefix %q must be 1 to 64 printable non-space ASCII characters and must not end with a digit", board.ErrInvalid, t.ExternalKeyPrefix)
	}
	return nil
}

func validTaskKeyPrefix(prefix string) bool {
	if prefix == "" || len(prefix) > 64 {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		if prefix[i] <= ' ' || prefix[i] > '~' {
			return false
		}
	}
	last := prefix[len(prefix)-1]
	return last < '0' || last > '9'
}

func mountDecide(mux *http.ServeMux, appearance config.ThemePreference, tasks TaskBoards, localFilesBaseURL string) {
	mux.HandleFunc("GET "+decidePath+"/{$}", redirectToDecide)
	mux.HandleFunc("GET /decide/themes.css", func(w http.ResponseWriter, r *http.Request) {
		serveStyles(w, r, theme.Stylesheet())
	})
	mux.HandleFunc("GET /decide/custom-themes.css", func(w http.ResponseWriter, r *http.Request) {
		serveStyles(w, r, appearance.Store.CSS())
	})
	mountPageAssets(mux, appearance, tasks, localFilesBaseURL,
		pageAsset{decidePath, "static/decide.html", "text/html; charset=utf-8"},
		pageAsset{"/decide/app.js", "static/app.js", "text/javascript; charset=utf-8"},
		pageAsset{"/decide/markup.js", "static/markup.js", "text/javascript; charset=utf-8"},
		pageAsset{"/decide/changes.js", "static/changes.js", "text/javascript; charset=utf-8"},
		pageAsset{"/decide/transport.js", "static/transport.js", "text/javascript; charset=utf-8"},
		pageAsset{"/decide/style.css", "static/style.css", "text/css; charset=utf-8"},
		pageAsset{"/decide/theme.js", "static/theme.js", "text/javascript; charset=utf-8"},
		pageAsset{"/decide/local-paths.js", "static/local-paths.js", "text/javascript; charset=utf-8"},
		pageAsset{"/decide/local-paths.css", "static/local-paths.css", "text/css; charset=utf-8"},
	)
}

func serveStyles(w http.ResponseWriter, r *http.Request, css string) {
	noStore(w)
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(css)))
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(css))
	}
}

func mountPageAssets(mux *http.ServeMux, appearance config.ThemePreference, tasks TaskBoards, localFilesBaseURL string, assets ...pageAsset) {
	for _, asset := range assets {
		data, err := decideAssets.ReadFile(asset.file)
		if err != nil {
			panic(err)
		}
		isPage := strings.HasPrefix(asset.contentType, "text/html")
		if isPage {
			mark := strings.ToUpper(brand.Name[:1])
			data = []byte(strings.NewReplacer(
				"{{brandMark}}", mark, "{{brandName}}", mark+brand.Name[1:],
				"{{examplePrompt}}", html.EscapeString(board.ExamplePostPrompt),
				"{{reviewCommand}}", html.EscapeString(brand.ReviewCommand),
				"{{localHost}}", brand.LocalHost(), "{{domainHost}}", brand.DomainHost,
				"{{taskKind}}", html.EscapeString(tasks.Kind), "{{taskKeyPrefix}}", html.EscapeString(tasks.ExternalKeyPrefix),
				"{{localFilesBaseURL}}", html.EscapeString(localFilesBaseURL),
			).Replace(string(data)))
		}
		decideWithSettings := data
		if asset.path == decidePath {
			data = bytes.ReplaceAll(data, []byte("{{settingsLink}}"), nil)
			decideWithSettings = bytes.ReplaceAll(decideWithSettings, []byte("{{settingsLink}}"), []byte(settingsLink))
		}
		// Hosts that proxy Decide on their own origin frame it. Nothing else is framed.
		ancestors := "'none'"
		if asset.path == decidePath {
			ancestors = "'self'"
		}
		mux.HandleFunc("GET "+asset.path, func(w http.ResponseWriter, r *http.Request) {
			content := data
			if asset.path == decidePath {
				_, pattern := mux.Handler(&http.Request{Method: http.MethodGet, URL: &url.URL{Path: "/settings"}})
				if pattern == "GET /settings" {
					content = decideWithSettings
				}
			}
			if isPage {
				base, custom := appearance.PageTheme()
				content = bytes.Replace(content, []byte("{{theme}}"), []byte(base), 1)
				var attr string
				if custom != "" {
					attr = ` data-custom-theme="` + html.EscapeString(custom) + `"`
				}
				content = bytes.Replace(content, []byte("{{customTheme}}"), []byte(attr), 1)
			}
			noStore(w)
			media := ""
			if ancestors == "'self'" {
				media = "img-src 'self' blob:; "
				if localFilesBaseURL != "" {
					media += "frame-src 'self'; "
				}
			}
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; "+media+"base-uri 'none'; frame-ancestors "+ancestors+"; form-action 'none'")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Content-Type", asset.contentType)
			w.Header().Set("Content-Length", strconv.Itoa(len(content)))
			if r.Method != http.MethodHead {
				_, _ = w.Write(content)
			}
		})
	}
}

func redirectToDecide(w http.ResponseWriter, r *http.Request) {
	target := url.URL{Path: decidePath, RawQuery: r.URL.RawQuery, ForceQuery: r.URL.ForceQuery}
	noStore(w)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Location", target.String())
	w.WriteHeader(http.StatusFound)
}

func (s server) humanTicket(r request) {
	var input struct {
		PrincipalID string            `json:"principal_id"`
		BoardIDs    []int64           `json:"board_ids"`
		ReturnLink  *board.ReturnLink `json:"return_link"`
	}
	if !r.read(&input) {
		return
	}
	ticket, err := s.service.MintHumanTicketWithReturnLink(r.Context(), r.cred, input.PrincipalID, input.BoardIDs, input.ReturnLink)
	reply(r.ResponseWriter, http.StatusCreated, struct {
		Ticket string `json:"ticket"`
	}{ticket}, err)
}

func reviewOrigin(r *http.Request) string {
	if r.TLS != nil {
		return "https://" + r.Host
	}
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if host == brand.DomainHost {
		return "https://" + r.Host
	}
	if host != "127.0.0.1" && host != "localhost" && host != brand.LocalHost() {
		return ""
	}
	return "http://" + r.Host
}

func (s server) browserOrigin(r *http.Request, bound string) string {
	if s.service.TrustForwardedHeaders() {
		host := r.Header.Get("X-Forwarded-Host")
		if host == "" {
			host = r.Host
		}
		forwarded := r.Header.Get("X-Forwarded-Proto") + "://" + host
		if s.service.TrustsOrigin(forwarded) {
			return forwarded
		}
	}
	// A proxy that preserves Host can establish a trusted origin during
	// exchange even when it doesn't send forwarded headers.
	candidate := bound
	if candidate == "" {
		candidate = r.Header.Get("Origin")
	}
	if (candidate == "http://"+r.Host || candidate == "https://"+r.Host) && s.service.TrustsOrigin(candidate) {
		return candidate
	}
	return reviewOrigin(r)
}

func (s server) exchangeTicket(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	origin := s.browserOrigin(r, "")
	if origin == "" || r.Header.Get("Origin") != origin {
		fail(w, board.ErrForbidden)
		return
	}
	var input struct {
		Ticket string `json:"ticket"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	secret, session, err := s.service.ExchangeHumanTicket(r.Context(), input.Ticket, origin)
	if err != nil {
		fail(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: secret, Path: prefix + "/", Expires: session.ExpiresAt,
		MaxAge:   max(1, int(time.Until(session.ExpiresAt).Seconds())),
		SameSite: http.SameSiteStrictMode, HttpOnly: true, Secure: strings.HasPrefix(origin, "https://"),
	})
	reply(w, http.StatusCreated, session, nil)
}

// MountDomainHandoff enables the local listener's verified domain transition.
func MountDomainHandoff(mux *http.ServeMux, service *board.Service, verified func(context.Context) bool) {
	s := server{service}
	mux.HandleFunc("POST "+prefix+"/human-sessions/domain-handoff", func(w http.ResponseWriter, r *http.Request) {
		noStore(w)
		source, err := url.Parse(reviewOrigin(r))
		if err != nil {
			fail(w, board.ErrForbidden)
			return
		}
		switch source.Hostname() {
		case "127.0.0.1", "localhost", brand.LocalHost():
		default:
			fail(w, board.ErrForbidden)
			return
		}
		cred, err := s.browserCredential(r)
		if err != nil {
			fail(w, err)
			return
		}
		if !verified(r.Context()) {
			fail(w, board.ErrConflict)
			return
		}
		const origin = "https://" + brand.DomainHost
		ticket, err := service.MintReviewHandoff(r.Context(), cred, origin)
		link := url.URL{Scheme: "https", Host: brand.DomainHost, Path: decidePath, Fragment: "ticket=" + ticket}
		reply(w, http.StatusCreated, map[string]string{"url": link.String()}, err)
	})
}

func (s server) browserSession(r *http.Request) (board.Credential, board.HumanSession, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return board.Credential{}, board.HumanSession{}, board.ErrUnauthenticated
	}
	cred := board.BrowserSession(cookie.Value)
	session, err := s.service.HumanSession(r.Context(), cred)
	if err != nil {
		return cred, session, err
	}
	origin := s.browserOrigin(r, session.Origin)
	requestOrigin := r.Header.Get("Origin")
	if origin == "" || (session.Origin != "" && session.Origin != origin) || (requestOrigin != "" && requestOrigin != origin) {
		return cred, session, board.ErrForbidden
	}
	return cred, session, nil
}

func (s server) currentSession(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	_, session, err := s.browserSession(r)
	reply(w, http.StatusOK, session, err)
}

func (s server) browserCredential(r *http.Request) (board.Credential, error) {
	cred, session, err := s.browserSession(r)
	if err != nil {
		return cred, err
	}
	return cred, s.checkBrowserRequest(r, session)
}

func (s server) checkBrowserRequest(r *http.Request, session board.HumanSession) error {
	csrf := r.Header.Get("X-CSRF-Token")
	mutation := r.Method != http.MethodGet && r.Method != http.MethodHead
	validCSRF := subtle.ConstantTimeCompare([]byte(csrf), []byte(session.CSRF)) == 1
	if mutation && (r.Header.Get("Origin") != s.browserOrigin(r, session.Origin) || !validCSRF) {
		return board.ErrForbidden
	}
	if !mutation && csrf != "" && !validCSRF {
		return board.ErrUnauthenticated
	}
	return nil
}
