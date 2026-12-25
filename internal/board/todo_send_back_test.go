package board_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/store"
)

func postTodo(t *testing.T, s *board.Service, cred board.Credential, subject string) board.Item {
	t.Helper()
	return must(s.Post(context.Background(), cred, 0, board.PostInput{Kind: "todo", Subject: subject, Body: "Write the report."}))
}

func TestTodoSendBack(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	posted := postTodo(t, s, agent, "Clean up the old flags")
	person := humanReviewer(t, s, admin, posted.BoardID)
	if posted.KindVersion != 4 {
		t.Fatalf("posted: %+v", posted)
	}
	if r := respond(s, person, posted, "send_back", "blank", " "); r.Outcome != "invalid" {
		t.Fatalf("send back without a reason: %+v", r)
	}
	if r := respond(s, agent, posted, "send_back", "agent-send", "no"); r.Outcome != "forbidden" {
		t.Fatalf("agent sent a todo back: %+v", r)
	}

	deferred := must(s.Defer(ctx, person, posted.ID, posted.Revision, true))
	sent := respond(s, person, deferred, "send_back", "send", "The flags are still in use.")
	if sent.Outcome != "sent_back" {
		t.Fatalf("send back: %+v", sent)
	}
	item := sent.Receipt.Item
	if item.State != "returned" || item.Terminal || item.StartedAt != nil || item.DeferredAt != nil || item.AttentionUnread ||
		item.SentBack == nil || item.SentBack.Note != "The flags are still in use." {
		t.Fatalf("sent back todo: %+v", item)
	}
	if _, err := s.Defer(ctx, person, item.ID, item.Revision, true); !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("deferred a sent-back todo: %v", err)
	}
	want := board.ItemCounts{Returned: 1}
	if got := must(s.List(ctx, agent, item.BoardID, board.ListFilter{})).Counts.ByKind["todo"]; got != want {
		t.Fatalf("counts: %+v", got)
	}
	summary := must(s.Inbox(ctx, agent, item.BoardID, 10))[0].Summary
	for _, part := range []string{"SENT BACK, NOT done", "The flags are still in use.", "The todo was not started", "waits for you"} {
		if !strings.Contains(summary, part) {
			t.Fatalf("summary lacks %q: %s", part, summary)
		}
	}
	if strings.Contains(summary, "action") {
		t.Fatalf("todo notice speaks of an action: %s", summary)
	}

	body := "Remove only the unused flags."
	reopened := must(s.UpdateAuthored(ctx, agent, item.ID, item.Revision, board.UpdateInput{Body: &body}))
	if reopened.State != "open" || reopened.SentBack != nil || reopened.Read || reopened.AttentionUnread {
		t.Fatalf("reopened: %+v", reopened)
	}
}

func TestSentBackTodoEndings(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	first := postTodo(t, s, agent, "Start after all")
	person := humanReviewer(t, s, admin, first.BoardID)
	send := func(i board.Item) board.Item {
		return respond(s, person, i, "send_back", fmt.Sprintf("send-%d", i.ID), "Not now.").Receipt.Item
	}

	item := send(first)
	if r := respond(s, person, item, "send_back", "twice", "again"); r.Outcome != "invalid" {
		t.Fatalf("sent back twice: %+v", r)
	}
	commented := respond(s, person, item, "comment", "more", "Ask again next month.")
	if commented.Outcome != "commented" || commented.Receipt.Item.SentBack == nil {
		t.Fatalf("comment: %+v", commented)
	}
	started := respond(s, person, item, "start", "go", "")
	if started.Outcome != "started" || started.Receipt.Item.State != "started" || started.Receipt.Item.StartedAt == nil || started.Receipt.Item.SentBack != nil {
		t.Fatalf("start a sent-back todo: %+v", started)
	}
	if r := respond(s, person, started.Receipt.Item, "send_back", "late", "Stop."); r.Outcome != "invalid" {
		t.Fatalf("sent back a started todo: %+v", r)
	}

	for n, end := range []struct {
		cred    board.Credential
		action  string
		outcome string
	}{{person, "done", "done"}, {person, "dropped", "dropped"}, {agent, "done", "done"}, {agent, "dropped", "dropped"}, {agent, "dismiss", "dismiss"}} {
		item := send(postTodo(t, s, agent, fmt.Sprintf("Ending %d", n)))
		before := len(must(s.Inbox(ctx, agent, item.BoardID, 100)))
		r := respond(s, end.cred, item, end.action, fmt.Sprintf("end-%d", n), "")
		if r.Outcome != "resolved" || r.Receipt.Item.Outcome != end.outcome || r.Receipt.Item.SentBack != nil {
			t.Fatalf("%s: %+v", end.action, r)
		}
		if end.action == "dismiss" && len(must(s.Inbox(ctx, agent, item.BoardID, 100))) != before {
			t.Fatal("dismiss made a notice")
		}
	}
	if r := respond(s, person, send(postTodo(t, s, agent, "No person dismiss")), "dismiss", "person-dismiss", ""); r.Outcome != "forbidden" {
		t.Fatalf("person dismissed: %+v", r)
	}
	if r := respond(s, agent, postTodo(t, s, agent, "Still open"), "dismiss", "open-dismiss", ""); r.Outcome != "invalid" {
		t.Fatalf("dismissed an open todo: %+v", r)
	}
}

// Annotations must not block the other responses once a todo takes them.
func TestTodoResponsesTakeAnnotations(t *testing.T) {
	s, _, agent, admin := fixture(t, board.ProjectMode)
	first := postTodo(t, s, agent, "Annotated")
	person := humanReviewer(t, s, admin, first.BoardID)
	for n, action := range []string{"send_back", "done", "dropped", "start"} {
		item := first
		if n > 0 {
			item = postTodo(t, s, agent, action)
		}
		r := must(s.Resolve(context.Background(), person, item.BoardID, board.Response{ActionID: action, ItemID: item.ID,
			ExpectedRevision: item.Revision, Action: action, Annotations: []board.Annotation{reportAnnotation()}}))
		if r.Receipt == nil || len(r.Receipt.Annotations) != 1 {
			t.Fatalf("%s: %+v", action, r)
		}
	}
}

// dump returns every row of the tables an upgrade could touch.
func dump(t *testing.T, db *sql.DB) map[string][]map[string]any {
	t.Helper()
	out := map[string][]map[string]any{}
	for _, table := range []string{"boards", "items", "receipts", "events", "notices", "notice_recipients", "members", "principals"} {
		rows := must(db.Query("SELECT * FROM " + table + " ORDER BY rowid"))
		columns := must(rows.Columns())
		for rows.Next() {
			values, pointers := make([]any, len(columns)), make([]any, len(columns))
			for n := range values {
				pointers[n] = &values[n]
			}
			if err := rows.Scan(pointers...); err != nil {
				t.Fatal(err)
			}
			row := map[string]any{}
			for n, column := range columns {
				row[column] = values[n]
				if column == "payload" {
					var decoded map[string]any
					if raw, ok := values[n].(string); ok && json.Unmarshal([]byte(raw), &decoded) == nil {
						row[column] = decoded
					}
				}
			}
			out[table] = append(out[table], row)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
	}
	return out
}

func TestOpenTodosGainSendBack(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "board.sqlite")
	db := must(store.Open(ctx, path))
	settings := board.Settings{Mode: board.NamedMode, Name: "test", AllowOverride: true}
	s := must(board.New(db, settings))
	admin := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "admin", Role: board.Administrator}, time.Time{}, 0)).Secret)
	var person board.Credential
	// Items on each earlier todo version, in every state an upgrade can meet.
	type seeded struct {
		id      int64
		version int
		state   string
	}
	var todos []seeded
	for version := 1; version <= 3; version++ {
		for _, state := range []string{"open", "deferred", "commented", "started", "done", "dropped"} {
			i := postTodo(t, s, admin, fmt.Sprintf("v%d %s", version, state))
			if person == (board.Credential{}) {
				person = humanReviewer(t, s, admin, i.BoardID)
			}
			must(db.ExecContext(ctx, `UPDATE items SET kind_version=?1, payload=json_set(payload,'$.kind_version',?1) WHERE id=?2`, version, i.ID))
			i = must(s.GetItem(ctx, admin, i.ID))
			switch state {
			case "deferred":
				must(s.Defer(ctx, person, i.ID, i.Revision, true))
			case "commented":
				respond(s, person, i, "comment", fmt.Sprintf("c-%d", i.ID), "Not this week.")
			case "started":
				respond(s, person, i, "start", fmt.Sprintf("s-%d", i.ID), "")
			case "done", "dropped":
				respond(s, person, i, state, fmt.Sprintf("r-%d", i.ID), "")
			}
			todos = append(todos, seeded{i.ID, version, state})
		}
	}
	// Rewind to the database an earlier release left behind.
	var schema int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	must(db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", schema-1)))
	before := dump(t, db)
	db.Close()

	db = must(store.Open(ctx, path))
	defer db.Close()
	after := dump(t, db)
	// Only the pinned version of a todo still waiting to be started may differ.
	upgradable := map[int64]bool{}
	for _, todo := range todos {
		upgradable[todo.id] = todo.state == "open" || todo.state == "deferred" || todo.state == "commented"
	}
	for _, row := range before["items"] {
		if upgradable[row["id"].(int64)] {
			row["kind_version"] = int64(4)
			row["payload"].(map[string]any)["kind_version"] = float64(4)
		}
	}
	for table, rows := range before {
		if !reflect.DeepEqual(rows, after[table]) {
			t.Fatalf("%s changed:\n%v\n%v", table, rows, after[table])
		}
	}

	s = must(board.New(db, settings))
	for _, todo := range todos {
		if !upgradable[todo.id] {
			continue
		}
		i := must(s.GetItem(ctx, admin, todo.id))
		if r := respond(s, person, i, "send_back", fmt.Sprintf("b-%d", i.ID), "No."); r.Outcome != "sent_back" {
			t.Fatalf("send back a v%d %s todo: %+v", todo.version, todo.state, r)
		}
	}
}

func TestImportedTodosGainSendBack(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	posted := postTodo(t, s, agent, "Template")
	old := posted
	old.ID, old.KindVersion, old.Subject = 900, 1, "From the old host"
	started := old
	now := time.Now().UTC()
	started.ID, started.State, started.StartedAt, started.UpdatedAt = 901, "started", &now, now
	done := old
	done.ID, done.State, done.Terminal, done.Outcome = 902, "resolved", true, "done"
	for range 2 {
		imported := must(s.ImportItems(ctx, admin, []board.ImportItem{{Item: old}, {Item: started}, {Item: done}}))
		if imported[0].KindVersion != 4 || imported[1].KindVersion != 1 || imported[2].KindVersion != 1 {
			t.Fatalf("imported versions: %d %d %d", imported[0].KindVersion, imported[1].KindVersion, imported[2].KindVersion)
		}
	}
}

// reportAnnotation comments on "report" in the body postTodo writes.
func reportAnnotation() board.Annotation {
	return board.Annotation{AnnotationID: "a1", Type: "COMMENT", StartPath: "body", EndPath: "body", StartOffset: 10, EndOffset: 16,
		SelectedTextHash: fmt.Sprintf("%x", sha256.Sum256([]byte("report"))), Prefix: "Write the ", Suffix: ".", Comment: "Which report?"}
}
