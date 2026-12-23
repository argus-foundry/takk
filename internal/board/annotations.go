package board

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Annotation anchors feedback in revision-local rendered authored text.
// Quote is output only: clients cannot choose what text is delivered.
type Annotation struct {
	AnnotationID     string `json:"annotation_id"`
	Type             string `json:"type"`
	StartPath        string `json:"start_path"`
	EndPath          string `json:"end_path"`
	StartOffset      int    `json:"start_offset"`
	EndOffset        int    `json:"end_offset"`
	SelectedTextHash string `json:"selected_text_hash"`
	Prefix           string `json:"prefix"`
	Suffix           string `json:"suffix"`
	Comment          string `json:"comment"`
	Quote            string `json:"quote,omitempty"`
	QuoteTruncated   bool   `json:"quote_truncated,omitempty"`
}

// Reject unsupported annotation operations (including replacement payloads)
// instead of accepting a successful receipt after silently dropping feedback.
func (a *Annotation) UnmarshalJSON(raw []byte) error {
	type wireAnnotation Annotation
	var wire wireAnnotation
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&wire); err != nil {
		return err
	}
	*a = Annotation(wire)
	return nil
}

type AnnotationOutcome struct {
	AnnotationID string `json:"annotation_id"`
	Outcome      string `json:"outcome"`
	Error        string `json:"error,omitempty"`
}

type boardTextField struct{ path, text string }

func boardTextFields(i Item, k Kind) []boardTextField {
	fields := []boardTextField{{"body", boardRenderedText(i.Body, true)}}
	for _, field := range k.Fields {
		switch field.Type {
		case FieldText:
			if value := fieldString(i.Fields, field.Key); value != "" {
				fields = append(fields, boardTextField{"fields." + field.Key, boardRenderedText(value, false)})
			}
		case FieldOptions:
			options, err := parseOptions(i.Fields[field.Key])
			if err != nil {
				continue
			}
			prefix := field.Key
			for _, option := range options.Options {
				for _, f := range []boardTextField{{"label", option.Label}, {"summary", option.Summary}, {"upside", option.Upside}, {"downside", option.Downside}} {
					if f.text != "" {
						fields = append(fields, boardTextField{prefix + "." + option.ID + "." + f.path, boardRenderedText(f.text, false)})
					}
				}
				if options.Recommended == option.ID && options.Reason != "" {
					path := prefix + ".reason"
					if i.Kind == "decision" {
						path = "reason"
					}
					fields = append(fields, boardTextField{path, boardRenderedText(options.Reason, false)})
				}
			}
		}
	}
	return fields
}

func annotationShapeError(a Annotation) string {
	switch {
	case !identifier.MatchString(a.AnnotationID):
		return "invalid annotation_id"
	case a.Type != "COMMENT" && a.Type != "DELETION":
		return "type must be COMMENT or DELETION"
	case len(a.Comment) > 4096 || !utf8.ValidString(a.Comment):
		return "comment exceeds 4 KiB or is not UTF-8"
	case a.Type == "COMMENT" && strings.TrimSpace(a.Comment) == "":
		return "COMMENT requires a comment"
	case utf8.RuneCountInString(a.Prefix) > 64 || utf8.RuneCountInString(a.Suffix) > 64:
		return "context exceeds 64 code points"
	case !utf8.ValidString(a.Prefix) || !utf8.ValidString(a.Suffix):
		return "invalid context"
	}
	return ""
}

// validateBoardAnnotations never reanchors: invalid text/hash/range returns an
// explicit per-annotation error and prevents the entire item's action.
func validateBoardAnnotations(i Item, k Kind, annotations []Annotation) ([]Annotation, []AnnotationOutcome, bool) {
	if len(annotations) == 0 {
		return nil, nil, true
	}
	fields := boardTextFields(i, k)
	allParts := make([]string, len(fields))
	for n, f := range fields {
		allParts[n] = f.text
	}
	seen := map[string]bool{}
	out := make([]Annotation, len(annotations))
	copy(out, annotations)
	outcomes := make([]AnnotationOutcome, 0, len(out))
	valid := len(out) <= 20
	for n, a := range out {
		problem := annotationShapeError(a)
		if len(out) > 20 {
			problem = "maximum 20 annotations per item"
		}
		if seen[a.AnnotationID] {
			problem = "duplicate annotation_id"
		}
		seen[a.AnnotationID] = true
		start, end := -1, -1
		for j, f := range fields {
			if f.path == a.StartPath {
				start = j
			}
			if f.path == a.EndPath {
				end = j
			}
		}
		if start < 0 || end < start {
			problem = "invalid source-field paths"
		}
		selected, before, after := "", "", ""
		if problem == "" {
			parts := make([]string, 0, end-start+1)
			for j := start; j <= end; j++ {
				units := utf16.Encode([]rune(fields[j].text))
				lo, hi := 0, len(units)
				if j == start {
					lo = a.StartOffset
				}
				if j == end {
					hi = a.EndOffset
				}
				boundary := func(p int) bool {
					return p >= 0 && p <= len(units) && (p == 0 || p == len(units) || units[p] < 0xdc00 || units[p] > 0xdfff)
				}
				if !boundary(lo) || !boundary(hi) || lo > hi {
					problem = "invalid UTF-16 offsets"
					break
				}
				parts = append(parts, string(utf16.Decode(units[lo:hi])))
				if j == start {
					before = string(utf16.Decode(units[:lo]))
				}
				if j == end {
					after = string(utf16.Decode(units[hi:]))
				}
			}
			selected = strings.Join(parts, "\n")
			if start > 0 {
				before = strings.Join(allParts[:start], "\n") + "\n" + before
			}
			if end+1 < len(fields) {
				after += "\n" + strings.Join(allParts[end+1:], "\n")
			}
			if problem == "" && (selected == "" || fmt.Sprintf("%x", sha256.Sum256([]byte(selected))) != a.SelectedTextHash) {
				problem = "selected text hash does not match rendered range"
			}
			if problem == "" && (!strings.HasSuffix(before, a.Prefix) || !strings.HasPrefix(after, a.Suffix)) {
				problem = "context does not match rendered range"
			}
		}
		outcome := AnnotationOutcome{AnnotationID: a.AnnotationID, Outcome: "accepted"}
		if problem != "" {
			outcome.Outcome, outcome.Error = "invalid", problem
			valid = false
		} else {
			out[n].Quote = boardUTF8Prefix(selected, 512)
			out[n].QuoteTruncated = out[n].Quote != selected
		}
		outcomes = append(outcomes, outcome)
	}
	return out, outcomes, valid
}

// ValidBoardAnnotationEnvelope bounds decoded feedback before any batch writes.
// Range/hash validation remains revision-local and yields per-annotation outcomes.
func ValidBoardAnnotationEnvelope(annotations []Annotation) bool {
	if len(annotations) > 20 {
		return false
	}
	for _, a := range annotations {
		if len(a.StartPath) > 128 || len(a.EndPath) > 128 || len(a.SelectedTextHash) > 64 ||
			len(a.AnnotationID) > 128 || len(a.Type) > 16 ||
			len(a.Comment) > 4096 || !utf8.ValidString(a.Comment) || utf8.RuneCountInString(a.Prefix) > 64 ||
			utf8.RuneCountInString(a.Suffix) > 64 || !utf8.ValidString(a.Prefix) || !utf8.ValidString(a.Suffix) {
			return false
		}
	}
	return true
}

func boardUTF8Prefix(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	if limit < 0 {
		return ""
	}
	for limit > 0 && !utf8.ValidString(text[:limit]) {
		limit--
	}
	return text[:limit]
}
