package embed_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/client"
	"github.com/argus-foundry/takk/embed"
)

func TestIntegrationBoardMigration(t *testing.T) {
	ctx := context.Background()
	server, err := embed.New(ctx, embed.Options{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	auth, err := server.Bootstrap(ctx, embed.BootstrapOptions{AdministratorID: "host", HumanID: "human", HumanName: "Aaron"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)
	admin, err := client.New(httpServer.URL, auth.AdministratorToken, httpServer.Client())
	if err != nil {
		t.Fatal(err)
	}
	input := client.CreateBoardRequest{Name: "Coordinator", ExternalKey: "role:1"}
	parent, err := admin.CreateBoard(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	again, err := admin.CreateBoard(ctx, input)
	if err != nil || again.ID != parent.ID {
		t.Fatalf("retry: %+v, %v", again, err)
	}
	child, err := admin.CreateBoard(ctx, client.CreateBoardRequest{Name: input.Name, ExternalKey: "role:2"})
	if err != nil {
		t.Fatal(err)
	}
	title, hide, order := "Child board", true, 3
	child, err = admin.UpdateBoard(ctx, child.ID, client.BoardPatch{Title: &title, ParentBoardID: &parent.ID, Hidden: &hide, SortOrder: &order})
	if err != nil || child.ParentBoardID != parent.ID || child.Title != title || !child.Hidden || child.SortOrder != order {
		t.Fatalf("update: %+v, %v", child, err)
	}
	if _, err := admin.UpdateBoard(ctx, parent.ID, client.BoardPatch{ParentBoardID: &child.ID}); err == nil {
		t.Fatal("parent cycle accepted")
	}
	roster, err := admin.ListBoards(ctx, client.BoardListQuery{})
	if err != nil || len(roster.Boards) != 2 || roster.Boards[1] != child {
		t.Fatalf("roster: %+v, %v", roster, err)
	}
	now := time.Now().UTC()
	options := json.RawMessage(`{"options":[{"id":"yes","label":"Yes","summary":"Proceed"},{"id":"no","label":"No","summary":"Wait"}],"recommended":"yes","reason":"Ready"}`)
	annotation := client.Annotation{AnnotationID: "annotation-1", Comment: "Historical annotation"}
	history := client.ImportItem{Item: client.Item{ID: 900, BoardID: parent.ID, Kind: "decision", KindVersion: 1,
		Subject: "Old decision", State: "resolved", Terminal: true, Outcome: "answered", Note: "Proceed",
		ResolvedBy: "Aaron", ResolvedByRole: client.Human, Read: true, CreatedAt: now.Add(-time.Hour), UpdatedAt: now, Choice: "yes",
		Fields: map[string]json.RawMessage{"options": options}, Annotations: []client.Annotation{annotation}},
		Receipts: []client.ImportReceipt{{Receipt: client.Receipt{ActionID: "answer-900", PrincipalID: "legacy-human",
			Action: "answer", Result: "resolved", Choice: "yes", Actor: "Aaron", At: now, OriginalUpdatedAt: now.Add(-time.Minute), Annotations: []client.Annotation{annotation}}}}}
	for range 2 {
		got, err := admin.ImportItems(ctx, []client.ImportItem{history})
		if err != nil || len(got.Items) != 1 || got.Items[0].ID != history.ID || got.Items[0].ResolvedBy != history.ResolvedBy ||
			!got.Items[0].Read || got.Items[0].AttentionUnread || got.Items[0].Choice != "yes" || got.Items[0].ResolvedByRole != client.Human ||
			!got.Items[0].CreatedAt.Equal(history.CreatedAt) || len(got.Items[0].Annotations) != 1 ||
			string(got.Items[0].Fields["options"]) != string(options) {
			t.Fatalf("import: %+v, %v", got, err)
		}
	}
	receipt, err := admin.GetReceipt(ctx, parent.ID, "answer-900", "legacy-human")
	if err != nil || receipt.Item.ID != history.ID || len(receipt.Annotations) != 1 || receipt.Actor != "Aaron" ||
		!receipt.OriginalUpdatedAt.Equal(history.Receipts[0].OriginalUpdatedAt) {
		t.Fatalf("imported receipt: %+v, %v", receipt, err)
	}
	changed := history
	changed.Note = "Different"
	pending := client.ImportItem{Item: client.Item{ID: 950, BoardID: child.ID, Kind: "todo", KindVersion: 1,
		Subject: "Parked todo", State: "started", CreatedAt: now, UpdatedAt: now, DeferredAt: &now, StartedAt: &now}}
	_, err = admin.ImportItems(ctx, []client.ImportItem{pending, changed})
	var apiErr *client.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "conflict" || !strings.Contains(apiErr.Message, "900") {
		t.Fatalf("conflicting import: %v", err)
	}
	if _, err = admin.GetItem(ctx, pending.ID); !errors.As(err, &apiErr) || apiErr.Code != "not_found" {
		t.Fatalf("import was not atomic: %v", err)
	}
	if got, err := admin.ImportItems(ctx, []client.ImportItem{pending}); err != nil || len(got.Items) != 1 ||
		got.Items[0].DeferredAt == nil || got.Items[0].StartedAt == nil || got.Items[0].Read || got.Items[0].AttentionUnread {
		t.Fatalf("imported deferred item: %+v, %v", got, err)
	}
	post, err := admin.PostItem(ctx, child.ID, client.PostInput{Kind: "fyi", Subject: "New item"})
	if err != nil || post.ID <= pending.ID {
		t.Fatalf("post after import: %+v, %v", post, err)
	}
	counts, err := admin.BoardCounts(ctx, nil)
	if err != nil || len(counts.Boards) != 2 || counts.Boards[0].Closed != 1 || counts.Boards[1].ByKind["fyi"].Open != 1 ||
		counts.Boards[1].Deferred != 1 || counts.Boards[1].Unread != 1 || counts.Boards[1].ByKind["fyi"].Ready != 1 {
		t.Fatalf("counts: %+v, %v", counts, err)
	}
	counts, err = admin.BoardCounts(ctx, []int64{child.ID})
	if err != nil || len(counts.Boards) != 1 || counts.Boards[0].BoardID != child.ID {
		t.Fatalf("selected counts: %+v, %v", counts, err)
	}
	inbox, err := admin.Inbox(ctx, client.InboxQuery{})
	if err != nil || len(inbox.Notices) != 0 {
		t.Fatalf("import produced notices: %+v, %v", inbox, err)
	}
	events, err := admin.Events(ctx, client.EventsQuery{})
	if err != nil || len(events.Events) != 1 || events.Events[0].BoardID != child.ID {
		t.Fatalf("events: %+v, %v", events, err)
	}
	testHistoricalOutcomes(t, admin, child.ID, now)
	ids := make([]int64, 33)
	for index := range ids {
		b, err := admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Review board", ExternalKey: fmt.Sprintf("review:%d", index)})
		if err != nil {
			t.Fatal(err)
		}
		if err := admin.SetMembership(ctx, b.ID, auth.HumanID, true); err != nil {
			t.Fatal(err)
		}
		ids[index] = b.ID
	}
	if _, err := admin.CreateHumanTicket(ctx, client.HumanTicketRequest{PrincipalID: auth.HumanID, BoardIDs: ids}); err != nil {
		t.Fatalf("ticket for 33 boards: %v", err)
	}
}

func testHistoricalOutcomes(t *testing.T, admin *client.Client, boardID int64, at time.Time) {
	t.Helper()
	ctx := t.Context()
	kind, err := admin.PublishKind(ctx, client.Kind{Key: "host/task", Label: "Task", Purpose: "Track authored work",
		Initial: "open", States: []client.State{{Key: "open"}, {Key: "done", Terminal: true}, {Key: "dropped", Terminal: true}}})
	if err != nil {
		t.Fatal(err)
	}
	fixtures := []struct {
		kind, state, outcome, note string
		version                    int
		terminal                   bool
	}{
		{"todo", "resolved", "dropped", "The task is obsolete", 1, true},
		{"fyi", "resolved", "dismissed", "", 1, true},
		{"fyi", "open", "", "", 1, false},
		{"action", "resolved", "done", "Checked the deployment", 1, true},
		{kind.Key, "done", "done", "", kind.Version, true},
		{kind.Key, "dropped", "dropped", "Requirements moved", kind.Version, true},
	}
	inputs := make([]client.ImportItem, 0, len(fixtures))
	for index, entry := range fixtures {
		item := client.Item{ID: int64(1000 + index), BoardID: boardID, Subject: "Historical " + entry.kind,
			Kind: entry.kind, KindVersion: entry.version, State: entry.state, Terminal: entry.terminal,
			Outcome: entry.outcome, Note: entry.note, CreatedAt: at, UpdatedAt: at}
		if entry.terminal {
			item.ResolvedBy = "Aaron"
		}
		if entry.kind == "action" {
			item.Fields = map[string]json.RawMessage{"blocking": json.RawMessage("false")}
		}
		input := client.ImportItem{Item: item}
		if entry.kind == "fyi" && !entry.terminal {
			input.Receipts = []client.ImportReceipt{{Receipt: client.Receipt{ActionID: "fyi-comment", Action: "comment",
				Result: "commented", PrincipalID: "legacy-human", Actor: "Aaron", Note: "Thanks for the note", At: at}}}
		}
		inputs = append(inputs, input)
	}
	result, err := admin.ImportItems(ctx, inputs)
	if err != nil || len(result.Items) != len(inputs) {
		t.Fatalf("historical outcomes import: %v", err)
	}
	for index, got := range result.Items {
		want := inputs[index]
		if got.ID != want.ID || got.Kind != want.Kind || got.KindVersion != want.KindVersion || got.State != want.State ||
			got.Terminal != want.Terminal || got.Outcome != want.Outcome || got.Note != want.Note || got.ResolvedBy != want.ResolvedBy {
			t.Fatalf("historical outcome %d = %+v, want %+v", index, got, want.Item)
		}
	}
	receipt, err := admin.GetReceipt(ctx, boardID, "fyi-comment", "legacy-human")
	if err != nil || receipt.Result != "commented" || receipt.Note != "Thanks for the note" || receipt.Item.Terminal {
		t.Fatalf("commented FYI receipt: %+v, %v", receipt, err)
	}
}

func TestHumanReviewBehindTrustedProxy(t *testing.T) {
	ctx := context.Background()
	proxy := httptest.NewUnstartedServer(nil)
	t.Cleanup(proxy.Close)
	origin := "https://" + proxy.Listener.Addr().String()
	server, err := embed.New(ctx, embed.Options{DataDir: t.TempDir(), TrustedOrigins: []string{origin}, HumanSessionBoardLimit: 1,
		TrustForwardedHeaders: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	auth, err := server.Bootstrap(ctx, embed.BootstrapOptions{AdministratorID: "host", HumanID: "human", HumanName: "Aaron"})
	if err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(server)
	t.Cleanup(upstream.Close)
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy.Config.Handler = &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.SetXForwarded()
	}}
	proxy.StartTLS()
	admin, err := client.New(upstream.URL, auth.AdministratorToken, upstream.Client())
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, name := range []string{"first", "second"} {
		b, err := admin.CreateBoard(ctx, client.CreateBoardRequest{Name: name, ExternalKey: name})
		if err != nil {
			t.Fatal(err)
		}
		if err := admin.SetMembership(ctx, b.ID, auth.HumanID, true); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
	}
	item, err := admin.PostItem(ctx, ids[0], client.PostInput{Kind: "decision", Subject: "Proceed?"})
	if err != nil {
		t.Fatal(err)
	}
	link := client.ReturnLink{URL: "/app", Label: "Back to host"}
	input := client.HumanTicketRequest{PrincipalID: auth.HumanID, BoardIDs: ids, ReturnLink: &link}
	if _, err := admin.CreateHumanTicket(ctx, input); err == nil {
		t.Fatal("custom board cap was not enforced")
	}
	input.BoardIDs = ids[:1]
	ticket, err := admin.CreateHumanTicket(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	proxy.Client().Jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	exchange, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/api/v1/human-sessions",
		strings.NewReader(fmt.Sprintf(`{"ticket":%q}`, ticket.Ticket)))
	if err != nil {
		t.Fatal(err)
	}
	exchange.Header.Set("Content-Type", "application/json")
	exchange.Header.Set("Origin", "https://untrusted.example")
	res, err := proxy.Client().Do(exchange)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("untrusted origin: %d", res.StatusCode)
	}
	browser, err := client.New(origin, "", proxy.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := browser.ExchangeHumanTicket(ctx, ticket.Ticket); err != nil {
		t.Fatal(err)
	}
	session, err := browser.CurrentHumanSession(ctx)
	if err != nil || session.ReturnLink == nil || *session.ReturnLink != link {
		t.Fatalf("current review: %+v, %v", session.ReturnLink, err)
	}
	direct, err := http.NewRequestWithContext(ctx, http.MethodGet, upstream.URL+"/api/v1/human-sessions/current", nil)
	if err != nil {
		t.Fatal(err)
	}
	publicURL, err := url.Parse(origin + "/api/v1/human-sessions/current")
	if err != nil {
		t.Fatal(err)
	}
	for _, cookie := range proxy.Client().Jar.Cookies(publicURL) {
		direct.AddCookie(cookie)
	}
	res, err = upstream.Client().Do(direct)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("session used on mismatched origin: %d", res.StatusCode)
	}
	noOrigin, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/api/v1/boards/%d/responses", origin, ids[0]),
		strings.NewReader(`{"actions":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	noOrigin.Header.Set("Content-Type", "application/json")
	noOrigin.Header.Set("X-CSRF-Token", session.CSRF)
	res, err = proxy.Client().Do(noOrigin)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("mutation without Origin: %d", res.StatusCode)
	}
	read := true
	attention, err := admin.SetAttention(ctx, item.ID, client.AttentionRequest{ExpectedRevision: item.Revision, Read: &read, AsHuman: auth.HumanID})
	if err != nil || !attention.Read {
		t.Fatalf("relayed read: %+v, %v", attention, err)
	}
	actions := []client.Response{
		{ItemID: item.ID, ExpectedRevision: item.Revision, ActionID: "answer-from-proxy", Action: "answer", Note: "Yes"},
	}
	if _, err := admin.RespondAsHuman(ctx, ids[0], "", actions); err == nil {
		t.Fatal("relay accepted an empty human identity")
	}
	relayed, err := admin.RespondAsHuman(ctx, ids[0], auth.HumanID, actions)
	if err != nil || len(relayed.Results) != 1 || relayed.Results[0].Receipt == nil || relayed.Results[0].Receipt.RelayedBy != "host" {
		t.Fatalf("relayed response: %+v, %v", relayed, err)
	}
	reply, err := browser.WithCSRF(session.CSRF).Respond(ctx, ids[0], actions)
	if err != nil || len(reply.Results) != 1 || reply.Results[0].Receipt == nil ||
		!reply.Results[0].Receipt.At.Equal(relayed.Results[0].Receipt.At) ||
		!reply.Results[0].Receipt.OriginalUpdatedAt.Equal(item.UpdatedAt) {
		t.Fatalf("proxied response: %+v, %v", reply, err)
	}
}

func TestUntrustedForwardingIgnored(t *testing.T) {
	const spoofed = "https://board.test:7743"
	server, err := embed.New(t.Context(), embed.Options{DataDir: t.TempDir(), TrustedOrigins: []string{spoofed}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7745/api/v1/human-sessions", strings.NewReader(`{"ticket":"bad"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", spoofed)
	req.Header.Set("X-Forwarded-Host", "board.test:7743")
	req.Header.Set("X-Forwarded-Proto", "https")
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("forwarded-origin exchange reached ticket authentication: %d", rr.Code)
	}
}

func TestRejectNoncanonicalTrustedOrigins(t *testing.T) {
	for _, origin := range []string{"https://EXAMPLE.test", "https://example.test:443", "http://example.test:80", "http://example.test:07743"} {
		t.Run(origin, func(t *testing.T) {
			server, err := embed.New(t.Context(), embed.Options{DataDir: t.TempDir(), TrustedOrigins: []string{origin}})
			if err == nil {
				server.Close()
				t.Fatalf("accepted noncanonical trusted origin %q", origin)
			}
		})
	}
}
