package embed_test

import (
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"github.com/argus-foundry/takk/client"
	"github.com/argus-foundry/takk/embed"
)

func archiveFixture(t *testing.T, allow bool) (admin, human *client.Client, hosted, plain client.Board) {
	t.Helper()
	ctx := t.Context()
	service := parityValue(embed.New(ctx, embed.Options{DataDir: t.TempDir(), AllowArchiveHostBoards: allow}))
	t.Cleanup(func() { _ = service.Close() })
	auth := parityValue(service.Bootstrap(ctx, embed.BootstrapOptions{AdministratorID: "host", HumanID: "human", HumanName: "Reviewer"}))
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	admin = parityValue(client.New(server.URL, auth.AdministratorToken, server.Client()))
	hosted = parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Hosted", ExternalKey: "host:1"}))
	plain = parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Plain", ExternalKey: "temporary"}))
	none := ""
	plain = parityValue(admin.UpdateBoard(ctx, plain.ID, client.BoardPatch{ExternalKey: &none}))
	for _, b := range []client.Board{hosted, plain} {
		if err := admin.SetMembership(ctx, b.ID, "human", true); err != nil {
			t.Fatal(err)
		}
	}
	ticket := parityValue(admin.CreateHumanTicket(ctx, client.HumanTicketRequest{PrincipalID: "human", BoardIDs: []int64{hosted.ID, plain.ID}}))
	httpClient := *server.Client()
	httpClient.Jar = parityValue(cookiejar.New(nil))
	human = parityValue(client.New(server.URL, "", &httpClient))
	session := parityValue(human.ExchangeHumanTicket(ctx, ticket.Ticket))
	human = human.WithCSRF(session.CSRF)
	if session.ArchiveHostBoards != allow {
		t.Fatalf("session archive_host_boards = %t, want %t", session.ArchiveHostBoards, allow)
	}
	return admin, human, hosted, plain
}

func TestHostBoardsStayHostManagedByDefault(t *testing.T) {
	ctx := t.Context()
	admin, human, hosted, plain := archiveFixture(t, false)
	_, err := human.ArchiveBoard(ctx, hosted.ID)
	var apiError *client.Error
	if !errors.As(err, &apiError) || apiError.StatusCode != http.StatusForbidden {
		t.Fatalf("archive host board = %v, want 403", err)
	}
	if got := parityValue(human.ArchiveBoard(ctx, plain.ID)); !got.Archived {
		t.Fatalf("archive plain board = %+v", got)
	}
	if got := parityValue(admin.UnarchiveBoard(ctx, plain.ID)); got.Archived {
		t.Fatalf("unarchive = %+v", got)
	}
}

func TestHostOptsInToArchivingItsBoards(t *testing.T) {
	ctx := t.Context()
	admin, human, hosted, _ := archiveFixture(t, true)
	if got := parityValue(human.ArchiveBoard(ctx, hosted.ID)); !got.Archived {
		t.Fatalf("archive host board = %+v", got)
	}
	if got := parityValue(admin.GetBoard(ctx, hosted.ID)); !got.Archived {
		t.Fatal("host does not see the archive")
	}
	if got := parityValue(human.UnarchiveBoard(ctx, hosted.ID)); got.Archived {
		t.Fatalf("restore = %+v", got)
	}
}
