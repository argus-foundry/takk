package mcp

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

var slugUnsafe = regexp.MustCompile(`[^a-z0-9]+`)

// optionID makes a stable id from a label: lowercase letters, digits and hyphens.
func optionID(label string, taken map[string]bool) string {
	id := strings.Trim(slugUnsafe.ReplaceAllString(strings.ToLower(label), "-"), "-")
	if len(id) > 40 {
		id = strings.Trim(id[:40], "-")
	}
	if id == "" || id == "other" {
		id = "option"
	}
	base := id
	for n := 2; taken[id]; n++ {
		suffix := "-" + strconv.Itoa(n)
		if len(base)+len(suffix) > 40 {
			base = strings.Trim(base[:40-len(suffix)], "-")
		}
		id = base + suffix
	}
	taken[id] = true
	return id
}

// normalizeOptions turns the shapes an agent commonly guesses into the one the
// server validates, so a decision posts on the first try:
//
//   - fields.options as an array (of option objects or plain strings), with
//     fields.recommended and fields.reason beside it;
//   - fields.options.options entries that are plain strings, or that use
//     description for summary, pros and cons for upside and downside, or have
//     no id (made from the label);
//   - fields.recommended or fields.reason beside an options object.
//
// Anything it cannot read is left alone for the server to explain.
func normalizeOptions(fields map[string]json.RawMessage) {
	raw, ok := fields["options"]
	if !ok || strings.TrimSpace(string(raw)) == "null" {
		return // absent, or an explicit clear on update
	}
	var list []json.RawMessage
	var shape map[string]json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		shape = map[string]json.RawMessage{}
	} else if json.Unmarshal(raw, &shape) != nil || shape == nil {
		return
	} else if err := json.Unmarshal(shape["options"], &list); err != nil {
		return
	}
	taken := map[string]bool{}
	for _, entry := range list {
		var object map[string]json.RawMessage
		if json.Unmarshal(entry, &object) == nil {
			var id string
			_ = json.Unmarshal(object["id"], &id)
			taken[id] = true
		}
	}
	text := func(object map[string]json.RawMessage, keys ...string) string {
		for _, key := range keys {
			var value string
			if json.Unmarshal(object[key], &value) == nil && value != "" {
				return value
			}
		}
		return ""
	}
	options := make([]map[string]string, 0, len(list))
	labelToID := map[string]string{}
	for _, entry := range list {
		var label string
		var object map[string]json.RawMessage
		item := map[string]string{}
		switch {
		case json.Unmarshal(entry, &label) == nil:
			item["label"] = label
		case json.Unmarshal(entry, &object) == nil:
			item["label"] = text(object, "label", "title", "name")
			item["id"] = text(object, "id")
			item["summary"] = text(object, "summary", "description")
			item["upside"] = text(object, "upside", "pros")
			item["downside"] = text(object, "downside", "cons")
		default:
			return
		}
		if item["label"] == "" {
			return
		}
		if item["id"] == "" {
			item["id"] = optionID(item["label"], taken)
		}
		labelToID[strings.ToLower(item["label"])] = item["id"]
		for key, value := range item {
			if value == "" {
				delete(item, key)
			}
		}
		options = append(options, item)
	}
	shape["options"], _ = json.Marshal(options)
	for _, key := range []string{"recommended", "reason"} {
		sibling, present := fields[key]
		if !present {
			continue
		}
		if _, inside := shape[key]; !inside {
			shape[key] = sibling
			delete(fields, key)
		}
	}
	// A recommendation named by its label is the option with that label.
	var recommended string
	if json.Unmarshal(shape["recommended"], &recommended) == nil {
		if id, ok := labelToID[strings.ToLower(recommended)]; ok {
			shape["recommended"], _ = json.Marshal(id)
		}
	}
	fields["options"], _ = json.Marshal(shape)
}
