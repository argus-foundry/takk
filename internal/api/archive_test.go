package api

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

func TestArchiveRoutes(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	admin, agent := bearer(f.admin), bearer(f.agent)
	b := decode[board.Board](t, f.call(t, "POST", "/api/v1/boards/resolve", 200, map[string]any{}, agent).Body)
	f.call(t, "PUT", fmt.Sprintf("/api/v1/boards/%d/members/human", b.ID), 204, map[string]any{"allowed": true}, admin)
	path := fmt.Sprintf("/api/v1/boards/%d", b.ID)

	// Agents can't archive; a human's browser session can, with CSRF.
	f.call(t, "POST", path+"/archive", http.StatusForbidden, nil, agent)
	const origin = "http://127.0.0.1:7337"
	ticket := must(f.service.MintHumanTicket(ctx, board.Bearer(f.human), "", []int64{b.ID}))
	login := f.call(t, "POST", "/api/v1/human-sessions", http.StatusCreated, map[string]string{"ticket": ticket}, map[string]string{"Origin": origin})
	session := decode[board.HumanSession](t, login.Body)
	if session.ArchiveHostBoards {
		t.Fatal("session reports host board archiving by default")
	}
	browser := map[string]string{"Cookie": login.Result().Cookies()[0].String(), "Origin": origin}
	f.call(t, "POST", path+"/archive", http.StatusForbidden, nil, browser)
	browser["X-CSRF-Token"] = session.CSRF
	// The session's ticket names only b, so another board the human belongs to is out of reach.
	other := decode[board.Board](t, f.call(t, "POST", "/api/v1/boards", http.StatusCreated, map[string]any{"name": "Other", "external_key": "other"}, admin).Body)
	f.call(t, "PUT", fmt.Sprintf("/api/v1/boards/%d/members/human", other.ID), 204, map[string]any{"allowed": true}, admin)
	f.service.AllowArchivingHostBoards(true)
	must(f.service.ArchiveBoard(ctx, board.Bearer(f.admin), other.ID))
	f.service.AllowArchivingHostBoards(false)
	f.call(t, "POST", fmt.Sprintf("/api/v1/boards/%d/unarchive", other.ID), http.StatusForbidden, nil, browser)
	archived := decode[board.Board](t, f.call(t, "POST", path+"/archive", 200, nil, browser).Body)
	if !archived.Archived || archived.ArchivedAt == nil {
		t.Fatalf("archive = %+v", archived)
	}

	// Discovery still lists it, marked, so an agent can restore it.
	list := decode[struct{ Boards []board.Board }](t, f.call(t, "GET", "/api/v1/boards", 200, nil, agent).Body)
	if len(list.Boards) != 1 || list.Boards[0].ID != b.ID || !list.Boards[0].Archived {
		t.Fatalf("agent list = %+v", list.Boards)
	}
	restored := decode[board.Board](t, f.call(t, "POST", path+"/unarchive", 200, nil, agent).Body)
	if restored.Archived || restored.ArchivedAt != nil {
		t.Fatalf("unarchive = %+v", restored)
	}
	f.call(t, "POST", "/api/v1/boards/999/unarchive", http.StatusForbidden, nil, agent)
}
