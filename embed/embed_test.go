package embed_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/client"
	"github.com/argus-foundry/takk/embed"
)

func TestEmbeddedBoardWorkflow(t *testing.T) {
	ctx := context.Background()
	options := embed.Options{DataDir: t.TempDir(), Settings: embed.Settings{AllowOverride: true}}
	server, err := embed.New(ctx, options)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	credentials := embed.BootstrapOptions{AdministratorID: "host", HumanID: "aaron", HumanName: "Aaron"}
	bootstrap, err := server.Bootstrap(ctx, credentials)
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := server.Bootstrap(ctx, credentials)
	if err != nil || bootstrap != repeated {
		t.Fatalf("bootstrap retry changed credentials (error %v)", err)
	}
	srv := httptest.NewServer(server)
	defer srv.Close()
	for path, status := range map[string]int{"/": 404, "/healthz": 204, "/decide": 200, "/decide/app.js": 200} {
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		if path == "/decide" {
			body, err := io.ReadAll(resp.Body)
			if err != nil || strings.Contains(string(body), `id="settings-link"`) {
				resp.Body.Close()
				t.Fatalf("embedded Decide should omit standalone settings navigation: %v", err)
			}
		}
		resp.Body.Close()
		if resp.StatusCode != status || path == "/healthz" && resp.Header.Get(embed.VersionHeader) != embed.Version {
			t.Fatalf("%s returned %d (version %q)", path, resp.StatusCode, resp.Header.Get(embed.VersionHeader))
		}
	}
	if _, err := os.Stat(filepath.Join(options.DataDir, "serve.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected lifecycle file serve.lock: %v", err)
	}
	// The host persists the administrator token. The board writes no credential file.
	if tokens, err := filepath.Glob(filepath.Join(options.DataDir, "*.token")); err != nil || len(tokens) != 0 {
		t.Fatalf("unexpected credential files %v: %v", tokens, err)
	}
	admin, err := client.New(srv.URL, bootstrap.AdministratorToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	b, err := admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Coordinator"})
	if err != nil {
		t.Fatal(err)
	}
	item, err := admin.PostItem(ctx, b.ID, client.PostInput{Kind: "decision", Subject: "Proceed?", Body: "Review the change."})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := admin.ListItems(ctx, b.ID, client.ListFilter{})
	if err != nil || len(snapshot.Items) != 1 || snapshot.Items[0].ID != item.ID {
		t.Fatalf("list items = %+v, %v", snapshot, err)
	}
	if err := admin.SetMembership(ctx, b.ID, bootstrap.HumanID, true); err != nil {
		t.Fatal(err)
	}
	ticket, err := admin.CreateHumanTicket(ctx, client.HumanTicketRequest{PrincipalID: bootstrap.HumanID, BoardIDs: []int64{b.ID}})
	if err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser, err := client.New(srv.URL, "", &http.Client{Jar: jar})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := browser.ExchangeHumanTicket(ctx, ticket.Ticket); err != nil {
		t.Fatal(err)
	}
	session, err := browser.CurrentHumanSession(ctx)
	if err != nil || session.PrincipalID != bootstrap.HumanID || session.DisplayName != credentials.HumanName {
		t.Fatalf("could not read human session: %v", err)
	}
	result, err := browser.WithCSRF(session.CSRF).Respond(ctx, b.ID, []client.Response{
		{ActionID: "answer-1", ItemID: item.ID, ExpectedRevision: item.Revision, Action: "answer", Note: "Proceed."},
	})
	if err != nil || len(result.Results) != 1 || result.Results[0].Receipt == nil {
		t.Fatalf("response = %+v, %v", result, err)
	}
	notices, err := admin.Inbox(ctx, client.InboxQuery{BoardID: b.ID})
	if err != nil || len(notices.Notices) != 1 || len(notices.Notices[0].Feedback) != 1 || notices.Notices[0].Feedback[0].ActionID != "answer-1" {
		t.Fatalf("inbox = %+v, %v", notices, err)
	}
	all, err := admin.Inbox(ctx, client.InboxQuery{})
	if err != nil || len(all.Notices) != 1 || all.Notices[0].BoardID != b.ID || all.Notices[0].Feedback[0].Actor != "Aaron" {
		t.Fatalf("cross-board inbox = %+v, %v", all, err)
	}
	_, err = admin.Events(ctx, client.EventsQuery{Cursor: "invalid"})
	var apiErr *client.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "invalid" || apiErr.Message == "" {
		t.Fatalf("expected typed API error, got %v", err)
	}
	page, err := admin.Events(ctx, client.EventsQuery{BoardID: b.ID})
	if err != nil {
		t.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	_, err = admin.Events(deadline, client.EventsQuery{BoardID: b.ID, Cursor: page.Cursor, Wait: 30 * time.Second})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("long poll returned %v", err)
	}

	srv.Close()
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := embed.New(ctx, options)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	credentials.AdministratorToken = bootstrap.AdministratorToken
	restored, err := restarted.Bootstrap(ctx, credentials)
	if err != nil || restored != bootstrap {
		t.Fatalf("could not restore credentials: %v", err)
	}
}
