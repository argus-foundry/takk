package mcp

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

func fieldsOf(t *testing.T, raw string) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

func optionsOf(t *testing.T, fields map[string]json.RawMessage) board.Options {
	t.Helper()
	var options board.Options
	if err := json.Unmarshal(fields["options"], &options); err != nil {
		t.Fatalf("options = %s: %v", fields["options"], err)
	}
	return options
}

func TestNormalizeOptionsAcceptsTheShapesAgentsGuess(t *testing.T) {
	cases := map[string]struct {
		in   string
		want board.Options
	}{
		"plain strings": {`{"options":["Dismiss it","Answer it instead"]}`,
			board.Options{Options: []board.Option{{ID: "dismiss-it", Label: "Dismiss it"}, {ID: "answer-it-instead", Label: "Answer it instead"}}}},
		"label and description": {`{"options":[{"label":"Ship","description":"now"},{"label":"Wait","description":"later"}]}`,
			board.Options{Options: []board.Option{{ID: "ship", Label: "Ship", Summary: "now"}, {ID: "wait", Label: "Wait", Summary: "later"}}}},
		"array with siblings": {`{"options":[{"label":"A","pros":"p","cons":"c"},{"label":"B"}],"recommended":"B","reason":"simpler"}`,
			board.Options{Options: []board.Option{{ID: "a", Label: "A", Upside: "p", Downside: "c"}, {ID: "b", Label: "B"}}, Recommended: "b", Reason: "simpler"}},
		"object missing ids with sibling recommended": {`{"options":{"options":[{"label":"Yes"},{"label":"No"}]},"recommended":"no"}`,
			board.Options{Options: []board.Option{{ID: "yes", Label: "Yes"}, {ID: "no", Label: "No"}}, Recommended: "no"}},
		"duplicate labels": {`{"options":["Same","Same"]}`,
			board.Options{Options: []board.Option{{ID: "same", Label: "Same"}, {ID: "same-2", Label: "Same"}}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			fields := fieldsOf(t, c.in)
			normalizeOptions(fields)
			if got := optionsOf(t, fields); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
			if _, ok := fields["recommended"]; ok {
				t.Error("a sibling recommended was left behind")
			}
		})
	}
}

func TestNormalizeOptionsLeavesTheRealShapeAndUnreadableInputAlone(t *testing.T) {
	for _, in := range []string{
		`{"options":{"options":[{"id":"a","label":"A"},{"id":"b","label":"B"}],"recommended":"a","reason":"r"}}`,
		`{"options":"just text"}`,
		`{"options":[1,2]}`,
		`{"summary":"no options field"}`,
	} {
		fields := fieldsOf(t, in)
		before := map[string]string{}
		for k, v := range fields {
			before[k] = string(v)
		}
		normalizeOptions(fields)
		for k, v := range fields {
			if k == "options" && in[:13] == `{"options":{"` {
				continue // re-marshalled with the same content
			}
			if before[k] != string(v) {
				t.Errorf("%s: field %s changed from %s to %s", in, k, before[k], v)
			}
		}
	}
}
