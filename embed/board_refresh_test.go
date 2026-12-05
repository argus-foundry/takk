package embed_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/argus-foundry/takk/client"
	"github.com/argus-foundry/takk/embed"
)

func refreshServer(t *testing.T) (*httptest.Server, *client.Client) {
	t.Helper()
	service := parityValue(embed.New(t.Context(), embed.Options{DataDir: t.TempDir()}))
	t.Cleanup(func() { _ = service.Close() })
	auth := parityValue(service.Bootstrap(t.Context(), embed.BootstrapOptions{
		AdministratorID: "host", HumanID: "human", HumanName: "Reviewer",
	}))
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	return server, parityValue(client.New(server.URL, auth.AdministratorToken, server.Client()))
}

func TestEventsHeadRace(t *testing.T) {
	_, admin := refreshServer(t)
	ctx := t.Context()
	first := parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "First", ExternalKey: "first"}))
	second := parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Second", ExternalKey: "second"}))
	emptyHead := parityValue(admin.EventsHead(ctx, client.EventsHeadQuery{BoardID: first.ID})).Cursor
	if emptyHead == "" {
		t.Fatal("empty board head must be resumable")
	}
	post := func(boardID int64) (client.Item, error) {
		return admin.PostItem(ctx, boardID, client.PostInput{Kind: "fyi", Subject: "Event"})
	}
	parityValue(post(first.ID))
	parityValue(post(second.ID))
	firstPage := parityValue(admin.Events(ctx, client.EventsQuery{BoardID: first.ID, Cursor: emptyHead}))
	if len(firstPage.Events) != 1 || firstPage.Events[0].BoardID != first.ID || firstPage.Resnapshot {
		t.Fatalf("following empty board head = %+v", firstPage)
	}

	for _, boardID := range []int64{first.ID, 0} {
		t.Run(fmt.Sprint(boardID), func(t *testing.T) {
			query := client.EventsHeadQuery{BoardID: boardID}
			before := parityValue(admin.EventsHead(ctx, query)).Cursor
			empty := parityValue(admin.Events(ctx, client.EventsQuery{BoardID: boardID, Cursor: before}))
			if before == "" || len(empty.Events) != 0 || empty.Resnapshot {
				t.Fatalf("following initial head = %+v", empty)
			}
			start := make(chan struct{})
			type writeResult struct {
				item client.Item
				err  error
			}
			write := make(chan writeResult, 1)
			ready := make(chan struct{})
			go func() {
				close(ready)
				<-start
				item, err := post(first.ID)
				write <- writeResult{item, err}
			}()
			<-ready
			close(start)
			racing := parityValue(admin.EventsHead(ctx, query)).Cursor
			result := <-write
			item := parityValue(result.item, result.err)
			after := parityValue(admin.EventsHead(ctx, query)).Cursor
			if after == before {
				t.Fatal("write did not advance the head")
			}
			var want []int64
			switch racing {
			case before:
				want = append(want, item.ID)
			case after:
			default:
				t.Fatalf("racing head = %q, want either %q or %q", racing, before, after)
			}
			laterBoard := first.ID
			if boardID == 0 {
				laterBoard = second.ID
			}
			want = append(want, parityValue(post(laterBoard)).ID, parityValue(post(first.ID)).ID)
			for n, id := range want {
				page := parityValue(admin.Events(ctx, client.EventsQuery{BoardID: boardID, Cursor: racing, Limit: 1}))
				if page.Resnapshot || page.More != (n+1 < len(want)) || len(page.Events) != 1 || page.Events[0].ItemID != id || page.Cursor == racing {
					t.Fatalf("page %d = %+v, want item %d", n, page, id)
				}
				racing = page.Cursor
			}
			end := parityValue(admin.Events(ctx, client.EventsQuery{BoardID: boardID, Cursor: racing}))
			if len(end.Events) != 0 || end.More || end.Resnapshot || end.Cursor != racing {
				t.Fatalf("following through end = %+v", end)
			}
		})
	}
}

func TestBoundedReadsHonorHumanSessionScope(t *testing.T) {
	server, admin := refreshServer(t)
	ctx := t.Context()
	allowed := parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Allowed", ExternalKey: "allowed"}))
	denied := parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Outside ticket", ExternalKey: "denied"}))
	for _, id := range []int64{allowed.ID, denied.ID} {
		if err := admin.SetMembership(ctx, id, "human", true); err != nil {
			t.Fatal(err)
		}
		item := parityValue(admin.PostItem(ctx, id, client.PostInput{Kind: "fyi", Subject: "Reviewed"}))
		result := parityValue(admin.Respond(ctx, id, []client.Response{{
			ActionID: fmt.Sprintf("dismiss-%d", id), ItemID: item.ID, ExpectedRevision: item.Revision, Action: "dismiss",
		}}))
		if result.Results[0].Outcome != "resolved" {
			t.Fatalf("dismiss: %+v", result)
		}
	}
	ticket := parityValue(admin.CreateHumanTicket(ctx, client.HumanTicketRequest{PrincipalID: "human", BoardIDs: []int64{allowed.ID}}))
	httpClient := *server.Client()
	httpClient.Jar = parityValue(cookiejar.New(nil))
	human := parityValue(client.New(server.URL, "", &httpClient))
	parityValue(human.ExchangeHumanTicket(ctx, ticket.Ticket))
	requireStatus := func(err error, status int) {
		t.Helper()
		var apiError *client.Error
		if !errors.As(err, &apiError) || apiError.StatusCode != status {
			t.Fatalf("expected HTTP %d, got %v", status, err)
		}
	}
	if got := parityValue(human.EventsHead(ctx, client.EventsHeadQuery{BoardID: allowed.ID})); got.Cursor == "" {
		t.Fatal("allowed board has an empty cursor")
	}
	_, err := human.EventsHead(ctx, client.EventsHeadQuery{BoardID: denied.ID})
	requireStatus(err, http.StatusForbidden)
	_, err = human.EventsHead(ctx, client.EventsHeadQuery{})
	requireStatus(err, http.StatusBadRequest)
	anonymous := parityValue(client.New(server.URL, "", server.Client()))
	_, err = anonymous.EventsHead(ctx, client.EventsHeadQuery{BoardID: allowed.ID})
	requireStatus(err, http.StatusUnauthorized)

	filter := client.ListFilter{Order: client.OrderRecentTerminal}
	view := parityValue(human.ListItems(ctx, allowed.ID, filter))
	if len(view.Items) != 1 || view.Items[0].BoardID != allowed.ID || !view.Items[0].Terminal {
		t.Fatalf("allowed history = %+v", view)
	}
	_, err = human.ListItems(ctx, denied.ID, filter)
	requireStatus(err, http.StatusForbidden)
}

func TestRecentTerminalPagination(t *testing.T) {
	_, admin := refreshServer(t)
	ctx := t.Context()
	board := parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "History", ExternalKey: "history"}))
	other := parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Other", ExternalKey: "other"}))
	task := parityValue(admin.PublishKind(ctx, client.Kind{
		Key: "host/task", Label: "Task", Purpose: "Track work", Initial: "open",
		States: []client.State{{Key: "open"}, {Key: "done", Terminal: true}},
	}))
	tie := time.Date(2026, time.December, 4, 8, 0, 0, 100_000_000, time.UTC)
	atOffset := tie.In(time.FixedZone("UTC+5:30", (5*60+30)*60))
	item := func(id int64, kind, state string, finish time.Time) client.ImportItem {
		return client.ImportItem{Item: client.Item{
			ID: id, BoardID: board.ID, Kind: kind, KindVersion: 1, Subject: fmt.Sprintf("Item %d", id),
			State: state, Terminal: state != "open", CreatedAt: finish.Add(-time.Hour), UpdatedAt: finish,
		}}
	}
	parityValue(admin.ImportItems(ctx, []client.ImportItem{
		item(15, "fyi", "resolved", tie.Truncate(time.Second)),
		item(20, "fyi", "resolved", tie),
		item(30, "decision", "resolved", atOffset),
		item(10, "fyi", "resolved", tie.Add(time.Nanosecond)),
		item(40, task.Key, "done", tie.Add(time.Hour)),
		item(50, "fyi", "open", tie.Add(2*time.Hour)),
	}))
	list := func(ctx context.Context, filter client.ListFilter) client.Snapshot {
		return parityValue(admin.ListItems(ctx, board.ID, filter))
	}
	checkIDs := func(page client.Snapshot, want ...int64) {
		t.Helper()
		var ids []int64
		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
		if !slices.Equal(ids, want) {
			t.Fatalf("item IDs = %v, want %v", ids, want)
		}
	}

	filter := client.ListFilter{Order: client.OrderRecentTerminal, ExcludeKind: task.Key, IncludeDefinitions: true, Limit: 2}
	first := list(ctx, filter)
	checkIDs(first, 10, 30)
	if first.NextPageCursor == "" || first.NextID != 0 || first.Cursor == "" || first.Counts.ByKind != nil || len(first.Definitions) != 2 {
		t.Fatalf("first page metadata = %+v", first)
	}
	filter.PageCursor = first.NextPageCursor
	second := list(ctx, filter)
	checkIDs(second, 20, 15)
	if second.NextPageCursor != "" {
		t.Fatalf("exact final page produced a cursor: %+v", second)
	}
	var apiError *client.Error
	for _, changes := range []func(*client.ListFilter){
		func(f *client.ListFilter) { f.Kind = "fyi" },
		func(f *client.ListFilter) { f.ExcludeKind = "" },
		func(f *client.ListFilter) { f.State = "resolved" },
	} {
		changed := filter
		changes(&changed)
		_, err := admin.ListItems(ctx, board.ID, changed)
		if !errors.As(err, &apiError) || apiError.StatusCode != http.StatusBadRequest {
			t.Fatalf("changed filters %+v accepted the cursor: %v", changed, err)
		}
	}
	_, err := admin.ListItems(ctx, other.ID, filter)
	if !errors.As(err, &apiError) || apiError.StatusCode != http.StatusBadRequest {
		t.Fatalf("another board accepted the cursor: %v", err)
	}
	for _, invalid := range []client.ListFilter{
		{Order: client.OrderRecentTerminal, PageCursor: "invalid"},
		{Order: client.OrderRecentTerminal, AfterID: 20},
		{PageCursor: first.NextPageCursor},
		{Order: "unknown"},
	} {
		_, err := admin.ListItems(ctx, board.ID, invalid)
		if !errors.As(err, &apiError) || apiError.StatusCode != http.StatusBadRequest {
			t.Fatalf("invalid query %+v returned %v", invalid, err)
		}
	}
	checkIDs(list(ctx, client.ListFilter{Order: client.OrderRecentTerminal, Kind: task.Key}), 40)
	checkIDs(list(ctx, client.ListFilter{Order: client.OrderRecentTerminal, Kind: task.Key, ExcludeKind: task.Key}))
	checkIDs(list(ctx, client.ListFilter{Order: client.OrderRecentTerminal, State: "resolved"}), 10, 30, 20, 15)
	checkIDs(list(ctx, client.ListFilter{IncludeClosed: true}), 10, 15, 20, 30, 40, 50)
}
