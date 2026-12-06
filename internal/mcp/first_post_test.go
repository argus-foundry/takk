package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

// The eight posts a fresh Claude desktop session made for "create a few demo
// examples on the board - one or two of each type". Two of them failed on the
// first try: the blocking action that also carried a trigger ("invalid board
// operation") and a decision whose JSON held an unescaped inner quote. Every one
// must post first time, with the exact inputs the agent sent (the decision here
// is the same text with the quote escaped, which is what reaches the server).
func TestDemoSessionPostsAllSucceedFirstTime(t *testing.T) {
	f := setup(t)
	_, session := startHTTP(t, f)
	call(t, session, "board_create", args{"name": "Takk demo", "select_for_session": true})
	posts := []args{
		{"kind": "decision", "subject": "[Demo] Which design system for the new onboarding prototype?", "body": "Sample decision.", "fields": args{"options": args{"options": []args{
			{"id": "merchant-dashboard", "label": "merchant-dashboard", "summary": "Matches the existing look", "upside": "Feels native", "downside": "Heavier bundle, more setup"},
			{"id": "shadcn", "label": "shadcn", "summary": "Thanx-tokenized shadcn/Tailwind theme", "upside": "Faster to compose", "downside": `Slightly less "real product" fidelity`}},
			"recommended": "shadcn", "reason": "Faster iteration for an early-stage concept."}}},
		{"kind": "decision", "subject": "[Demo] Rotate the TypeSafe key now or after this sprint?", "body": "Sample.", "fields": args{"options": args{"options": []args{
			{"id": "now", "label": "Rotate now", "summary": "Rotate the key today", "upside": "Closes the window", "downside": "Brief outage"},
			{"id": "after-sprint", "label": "Rotate after sprint", "summary": "Wait", "upside": "No risk", "downside": "Window stays open"}}, "recommended": "now", "reason": "Safer."}}},
		{"kind": "fyi", "subject": "[Demo] Completed milestone example", "body": "Sample FYI."},
		{"kind": "fyi", "subject": "[Demo] Risk/finding example", "body": "Sample FYI."},
		{"kind": "action", "subject": "[Demo] Grant access example (blocking)", "body": "Sample.", "fields": args{"blocking": true, "trigger": "Demo only — no real trigger"}},
		{"kind": "action", "subject": "[Demo] Run a local command example (non-blocking)", "body": "Sample.", "fields": args{"blocking": false, "command": "devbox run cli:build"}},
		{"kind": "todo", "subject": "[Demo] Future work example with a trigger", "body": "Sample.", "fields": args{"trigger": "Upstream vendor/shadcn-ds minor version bump"}},
		{"kind": "todo", "subject": "[Demo] Future work example, no specific trigger", "body": "Sample."},
	}
	for _, post := range posts {
		result := call(t, session, "board_post", post)
		if result.IsError {
			t.Errorf("%v: rejected: %s", post["subject"], resultText(result))
		}
	}
}

// A trigger on a blocking action is a description: the action is not made to wait, so the human is told now.
func TestBlockingActionWithTriggerIsNotPending(t *testing.T) {
	f := setup(t)
	_, session := startHTTP(t, f)
	call(t, session, "board_create", args{"name": "manual", "select_for_session": true})
	blocking := output[board.Item](t, call(t, session, "board_post", args{"kind": "action", "subject": "Grant access", "body": "Now.",
		"fields": args{"blocking": true, "trigger": "Demo only"}}))
	if string(blocking.Fields["trigger"]) != `"Demo only"` || blocking.Fields["trigger_pending"] != nil || !blocking.AttentionUnread {
		t.Fatalf("blocking action: fields %v, unread %v", blocking.Fields, blocking.AttentionUnread)
	}
	// Without blocking, a trigger still means the item waits for it.
	waiting := output[board.Item](t, call(t, session, "board_post", args{"kind": "action", "subject": "Later", "body": "When ready.",
		"fields": args{"blocking": false, "trigger": "After approval"}}))
	var pending bool
	_ = json.Unmarshal(waiting.Fields["trigger_pending"], &pending)
	if !pending || waiting.AttentionUnread {
		t.Fatalf("waiting action: fields %v, unread %v", waiting.Fields, waiting.AttentionUnread)
	}
}

// Every rejection a first-time post can hit names the field and what is expected, never just "invalid board operation".
func TestPostRejectionsNameTheFieldAndTheExpectedShape(t *testing.T) {
	f := setup(t)
	_, session := startHTTP(t, f)
	call(t, session, "board_create", args{"name": "manual", "select_for_session": true})
	for name, tc := range map[string]struct {
		post args
		want []string
	}{
		"blocking action waiting on a trigger": {args{"kind": "action", "subject": "S", "body": "B", "fields": args{"blocking": true, "trigger": "x", "trigger_pending": true}},
			[]string{"trigger_pending", "blocking", "false"}},
		"action without blocking":   {args{"kind": "action", "subject": "S", "body": "B"}, []string{"fields.blocking", "required", "true or false"}},
		"blocking as a string":      {args{"kind": "action", "subject": "S", "body": "B", "fields": args{"blocking": "yes"}}, []string{"blocking", "true or false"}},
		"unknown field":             {args{"kind": "fyi", "subject": "S", "body": "B", "fields": args{"severity": "high"}}, []string{"severity", "kind fyi"}},
		"pending without a trigger": {args{"kind": "todo", "subject": "S", "body": "B", "fields": args{"trigger_pending": true}}, []string{"trigger_pending", "trigger"}},
		"blank trigger":             {args{"kind": "todo", "subject": "S", "body": "B", "fields": args{"trigger": "  "}}, []string{"fields.trigger", "blank"}},
		"empty subject":             {args{"kind": "fyi", "subject": " ", "body": "B"}, []string{"subject", "required"}},
		"subject with a newline":    {args{"kind": "fyi", "subject": "a\nb", "body": "B"}, []string{"subject", "one line"}},
		"bad kind key":              {args{"kind": "Not A Kind", "subject": "S", "body": "B"}, []string{"kind", "board_kinds"}},
		"decision with no options":  {args{"kind": "decision", "subject": "S?", "body": "B", "fields": args{"options": args{"options": []args{{"label": "only"}}}}}, []string{"fields.options.options", "2 to 4"}},
	} {
		result := call(t, session, "board_post", tc.post)
		text := resultText(result)
		if !result.IsError {
			t.Errorf("%s: posted, want a rejection", name)
			continue
		}
		if text == board.ErrInvalid.Error() {
			t.Errorf("%s: bare %q", name, text)
		}
		for _, want := range tc.want {
			if !strings.Contains(text, want) {
				t.Errorf("%s: %q does not mention %q", name, text, want)
			}
		}
	}
}

// The agent cannot be corrected after a JSON parse failure in the client, so the guidance that prevents it must
// reach it up front, in the session instructions and the post tool's description.
func TestQuotingGuidanceReachesTheAgent(t *testing.T) {
	f := setup(t)
	_, session := startHTTP(t, f)
	if !strings.Contains(session.InitializeResult().Instructions, "do not put a double quote inside") {
		t.Error("session instructions do not warn about double quotes")
	}
	tools, err := session.ListTools(t.Context(), nil)
	must(t, err)
	for _, tool := range tools.Tools {
		if tool.Name == "board_post" {
			if !strings.Contains(tool.Description, "no double quotes") || !strings.Contains(tool.Description, "fields.blocking") {
				t.Errorf("board_post description: %s", tool.Description)
			}
			return
		}
	}
	t.Fatal("no board_post tool")
}
