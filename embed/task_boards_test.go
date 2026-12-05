package embed_test

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/embed"
)

func decidePage(t *testing.T, options embed.Options) string {
	t.Helper()
	options.DataDir = t.TempDir()
	server, err := embed.New(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)
	resp, err := srv.Client().Get(srv.URL + "/decide")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("GET /decide = %d, %v", resp.StatusCode, err)
	}
	return string(body)
}

func TestTaskBoardsUnsetRendersNoTaskConfiguration(t *testing.T) {
	page := decidePage(t, embed.Options{})
	for _, attr := range []string{`data-task-kind=""`, `data-task-key-prefix=""`} {
		if !strings.Contains(page, attr) {
			t.Fatalf("Decide without task boards should render %s", attr)
		}
	}
	if strings.Contains(page, "{{task") {
		t.Fatal("Decide left a task-board placeholder unreplaced")
	}
}

func TestTaskBoardsRenderIntoDecide(t *testing.T) {
	page := decidePage(t, embed.Options{TaskBoards: &embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: "host:task:"}})
	for _, attr := range []string{`data-task-kind="host/task"`, `data-task-key-prefix="host:task:"`} {
		if !strings.Contains(page, attr) {
			t.Fatalf("Decide should render %s", attr)
		}
	}
	escaped := decidePage(t, embed.Options{TaskBoards: &embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: `a"<b>&-`}})
	if !strings.Contains(escaped, `data-task-key-prefix="a&#34;&lt;b&gt;&amp;-"`) {
		t.Fatal("Decide should HTML-escape the task-board prefix")
	}
}

func TestTaskBoardsRejectInvalidOptions(t *testing.T) {
	for name, test := range map[string]struct {
		boards embed.TaskBoards
		field  string
	}{
		"empty option":         {embed.TaskBoards{}, "Kind"},
		"empty kind":           {embed.TaskBoards{ExternalKeyPrefix: "host:task:"}, "Kind"},
		"built-in kind":        {embed.TaskBoards{Kind: "todo", ExternalKeyPrefix: "host:task:"}, "Kind"},
		"malformed kind":       {embed.TaskBoards{Kind: "Host/Task", ExternalKeyPrefix: "host:task:"}, "Kind"},
		"empty prefix":         {embed.TaskBoards{Kind: "host/task"}, "ExternalKeyPrefix"},
		"prefix with space":    {embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: "host task:"}, "ExternalKeyPrefix"},
		"prefix ends in digit": {embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: "task1"}, "ExternalKeyPrefix"},
		"prefix too long":      {embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: strings.Repeat("a", 65)}, "ExternalKeyPrefix"},
		"prefix not ASCII":     {embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: "tâche:"}, "ExternalKeyPrefix"},
		"prefix with control":  {embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: "host\x00:"}, "ExternalKeyPrefix"},
	} {
		t.Run(name, func(t *testing.T) {
			boards := test.boards
			server, err := embed.New(context.Background(), embed.Options{DataDir: t.TempDir(), TaskBoards: &boards})
			if server != nil {
				_ = server.Close()
				t.Fatal("embed.New returned a server for invalid task boards")
			}
			if !errors.Is(err, embed.ErrInvalid) || !strings.Contains(err.Error(), "TaskBoards."+test.field) {
				t.Fatalf("embed.New error = %v, want invalid TaskBoards.%s", err, test.field)
			}
		})
	}
}

func TestTaskBoardsAcceptLongestPrefix(t *testing.T) {
	boards := embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: strings.Repeat("a", 64)}
	server, err := embed.New(context.Background(), embed.Options{DataDir: t.TempDir(), TaskBoards: &boards})
	if err != nil {
		t.Fatal(err)
	}
	_ = server.Close()
}
