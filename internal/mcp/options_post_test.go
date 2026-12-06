package mcp

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

// The decision example in the board-usage skill must post as written.
func TestSkillDecisionExamplePosts(t *testing.T) {
	skill, err := os.ReadFile("../../plugin/skills/board-usage/SKILL.md")
	must(t, err)
	block := regexp.MustCompile("(?s)```json\n(.*?)\n```").FindSubmatch(skill)
	if block == nil {
		t.Fatal("no json example in the board-usage skill")
	}
	var example args
	must(t, json.Unmarshal(block[1], &example))

	f := setup(t)
	_, session := startHTTP(t, f)
	call(t, session, "board_create", args{"name": "manual", "select_for_session": true})
	item := output[board.Item](t, call(t, session, "board_post", example))
	var options board.Options
	must(t, json.Unmarshal(item.Fields["options"], &options))
	if len(options.Options) != 2 || options.Recommended != "wait" {
		t.Fatalf("posted options = %+v", options)
	}

	// The shapes an agent guessed in practice post on the first try too.
	for name, fields := range map[string]args{
		"strings":    {"options": []string{"Dismiss it", "Answer it instead"}},
		"flat array": {"options": []args{{"label": "Yes", "description": "now"}, {"label": "No"}}, "recommended": "No", "reason": "Safer."},
	} {
		posted := output[board.Item](t, call(t, session, "board_post", args{"kind": "decision", "subject": name + "?", "body": "Body.", "fields": fields}))
		var got board.Options
		must(t, json.Unmarshal(posted.Fields["options"], &got))
		if len(got.Options) != 2 || got.Options[0].ID == "" {
			t.Errorf("%s: options = %+v", name, got)
		}
	}
}

func TestOptionsErrorsNameTheProperty(t *testing.T) {
	f := setup(t)
	_, session := startHTTP(t, f)
	call(t, session, "board_create", args{"name": "manual", "select_for_session": true})
	for name, c := range map[string]struct {
		options any
		want    string
	}{
		"label missing": {args{"options": []args{{"id": "a", "label": "A"}, {"id": "b"}}}, "fields.options.options[1].label is required"},
		"bad id":        {args{"options": []args{{"id": "A B", "label": "A"}, {"id": "b", "label": "B"}}}, "fields.options.options[0].id"},
		"one option":    {args{"options": []args{{"id": "a", "label": "A"}}}, "has 1 entries; it needs 2 to 4"},
		"bad recommend": {args{"options": []args{{"id": "a", "label": "A"}, {"id": "b", "label": "B"}}, "recommended": "c"}, `fields.options.recommended "c" is not one of the option ids`},
		"extra key":     {args{"options": []args{{"id": "a", "label": "A"}, {"id": "b", "label": "B"}}, "choices": 1}, "fields.options.choices is not a property"},
		"wrong type":    {"text", `fields.options must be an object`},
		"reserved id":   {args{"options": []args{{"id": "Other", "label": "A"}, {"id": "b", "label": "B"}}}, `fields.options.options[0].id "Other"`},
		"note rule":     {args{"options": []args{{"id": "a", "label": "A"}, {"id": "b", "label": "B"}}, "require_alternate_note": true}, "fields.options.require_alternate_note needs fields.options.recommended"},
	} {
		result := call(t, session, "board_post", args{"kind": "decision", "subject": name, "body": "Body.", "fields": args{"options": c.options}})
		requireError(t, result, c.want)
		requireError(t, result, "Expected An object, not an array")
	}
	// An array the server cannot read (no labels) is explained, not silently accepted.
	requireError(t, call(t, session, "board_post", args{"kind": "decision", "subject": "x", "body": "Body.", "fields": args{"options": []int{1, 2}}}), "must be an object")
}
