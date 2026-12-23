package board

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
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

// The rendered-text rules below mirror markup.js; TestRenderedTextMatchesDecide
// compares the two.
var boardInline = regexp.MustCompile("`[^`]+`|\\*\\*[^*]+\\*\\*|~~[^~ \t](?:[^~]*[^~ \t])?~~|\\[([^\\[\\]\r\n]+)\\]\\(")

// Match ECMAScript's whitespace and line terminators exactly: Go's \s and
// TrimSpace disagree with the page on BOM, NBSP, NEL and CRLF list endings.
const boardJSWhitespace = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

// ECMAScript's "." also stops at these.
const boardLine = `[^\r\x{2028}\x{2029}]*`

var (
	boardFence    = regexp.MustCompile("^( {0,3})(?:(`{3,})[^`]*|(~{3,})" + boardLine + ")$")
	boardFenceEnd = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})[ \t]*$")
	boardHeading  = regexp.MustCompile(`^ {0,3}#{1,6}[ \t](` + boardLine + `)$`)
	boardRule     = regexp.MustCompile(`^ {0,3}(?:-(?:[ \t]*-){2,}|\*(?:[ \t]*\*){2,}|_(?:[ \t]*_){2,})[ \t]*$`)
	boardQuote    = regexp.MustCompile(`^ {0,3}> ?(` + boardLine + `)$`)
	boardBullet   = regexp.MustCompile(`^[\t\n\x0B\f\r \x{00A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}]*(?:[-*+] |\d+\. )(` + boardLine + `)$`)
	boardTask     = regexp.MustCompile(`^\[[ xX]\](?:[ \t]|$)(` + boardLine + `)$`)
	boardRuleCell = regexp.MustCompile(`^:?-+:?$`)
)

const boardMaxQuoteDepth = 8

// Empty cells added to short rows per text.
const boardMaxPaddedCells = 1000

func boardHeadingText(text string) string {
	trimmed := strings.TrimRight(text, " \t")
	open := strings.TrimRight(trimmed, "#")
	if len(open) < len(trimmed) && (open == "" || strings.HasSuffix(open, " ") || strings.HasSuffix(open, "\t")) {
		text = open
	}
	return strings.Trim(text, boardJSWhitespace)
}

func boardInlineText(text string) string {
	var out strings.Builder
	var parens map[int]int
	at, pos := 0, 0
	for {
		m := boardInline.FindStringSubmatchIndex(text[pos:])
		if m == nil {
			break
		}
		start, next := pos+m[0], pos+m[1]
		if m[2] >= 0 {
			if parens == nil {
				parens = boardParens(text)
			}
			end, ok := parens[next-1]
			if !ok {
				pos = next
				continue
			}
			out.WriteString(text[at:start])
			if boardSafeDestination(text[next:end]) {
				out.WriteString(text[pos+m[2] : pos+m[3]])
			} else {
				out.WriteString(text[start : end+1])
			}
			at, pos = end+1, end+1
			continue
		}
		out.WriteString(text[at:start])
		switch token := text[start:next]; token[0] {
		case '`':
			out.WriteString(token[1 : len(token)-1])
		default:
			out.WriteString(boardInlineText(token[2 : len(token)-2]))
		}
		at, pos = next, next
	}
	out.WriteString(text[at:])
	return out.String()
}

// boardParens maps each opening parenthesis to the one that closes it.
func boardParens(text string) map[int]int {
	var open []int
	pairs := map[int]int{}
	for n := range len(text) {
		switch text[n] {
		case '(':
			open = append(open, n)
		case ')':
			if len(open) > 0 {
				pairs[open[len(open)-1]] = n
				open = open[:len(open)-1]
			}
		}
	}
	return pairs
}

// The same rule as SAFE_DESTINATION in markup.js, with ECMAScript's "." and "$".
var boardDestination = regexp.MustCompile("(?i)^(?:https?://(?:[^/\\\\?#]*@)?(?:\\[[0-9a-f:.]+\\]|[^/\\\\?#:@\\[\\]<>{}|^$%\"`]+)(?::[0-9]*)?(?:[/?#]|$)|mailto:[^?#])")

func boardSafeDestination(destination string) bool {
	return !strings.ContainsAny(destination, boardJSWhitespace) &&
		!strings.ContainsFunc(destination, func(r rune) bool { return r < 0x20 || r == 0x7f }) &&
		boardDestination.MatchString(destination)
}

// boardCells splits a pipe table line, or returns nil without a dividing pipe.
func boardCells(line string) []string {
	text := strings.Trim(line, boardJSWhitespace)
	var parts []string
	var part strings.Builder
	for n := 0; n < len(text); n++ {
		switch {
		case text[n] == '\\' && n+1 < len(text) && text[n+1] == '|':
			part.WriteByte('|')
			n++
		case text[n] == '`':
			if end := strings.IndexByte(text[n+1:], '`'); end > 0 {
				part.WriteString(strings.ReplaceAll(text[n:n+end+2], `\|`, "|"))
				n += end + 1
			} else {
				part.WriteByte('`')
			}
		case text[n] == '|':
			parts = append(parts, part.String())
			part.Reset()
		default:
			part.WriteByte(text[n])
		}
	}
	if len(parts) == 0 {
		return nil
	}
	parts = append(parts, part.String())
	if strings.HasPrefix(text, "|") {
		parts = parts[1:]
	}
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	for n := range parts {
		parts[n] = strings.Trim(parts[n], boardJSWhitespace)
	}
	return parts
}

// boardTable returns the rows of the table starting at line n and the line
// after it, or no rows when there is no table there.
func boardTable(lines []string, n int, budget *int) ([]string, int) {
	head := boardCells(lines[n])
	if len(head) == 0 || boardBullet.MatchString(lines[n]) || n+1 >= len(lines) {
		return nil, n
	}
	rule := boardCells(lines[n+1])
	if len(rule) != len(head) || slices.ContainsFunc(rule, func(c string) bool { return !boardRuleCell.MatchString(c) }) {
		return nil, n
	}
	render := func(cells []string) string {
		for i := range cells {
			cells[i] = boardInlineText(cells[i])
		}
		return strings.Join(cells, "\t")
	}
	width := len(head)
	rows := []string{render(head)}
	end := n + 2
	for ; end < len(lines); end++ {
		line := lines[end]
		if boardFence.MatchString(line) || boardHeading.MatchString(line) || boardRule.MatchString(line) ||
			boardQuote.MatchString(line) || boardBullet.MatchString(line) {
			break
		}
		row := boardCells(line)
		if row == nil {
			break
		}
		if len(row) > width {
			row = append(row[:width-1], strings.Join(row[width-1:], " | "))
		}
		for ; len(row) < width && *budget > 0; *budget-- {
			row = append(row, "")
		}
		rows = append(rows, render(row))
	}
	return rows, end
}

func boardBlocks(lines []string, depth int, budget *int) string {
	var blocks []string
	paragraph := false
	add := func(text string) {
		blocks = append(blocks, text)
		paragraph = false
	}
	for n := 0; n < len(lines); n++ {
		line := lines[n]
		if fence := boardFence.FindStringSubmatch(line); fence != nil {
			marker := fence[2] + fence[3]
			var content []string
			for n++; n < len(lines); n++ {
				if end := boardFenceEnd.FindStringSubmatch(lines[n]); end != nil && strings.HasPrefix(end[1], marker) {
					break
				}
				stripped := lines[n]
				for range len(fence[1]) {
					stripped = strings.TrimPrefix(stripped, " ")
				}
				content = append(content, stripped)
			}
			add(strings.Join(content, "\n"))
			continue
		}
		if m := boardHeading.FindStringSubmatch(line); m != nil {
			add(boardInlineText(boardHeadingText(m[1])))
			continue
		}
		if boardRule.MatchString(line) {
			add("")
			continue
		}
		if depth < boardMaxQuoteDepth && boardQuote.MatchString(line) {
			var quoted []string
			for ; n < len(lines); n++ {
				m := boardQuote.FindStringSubmatch(lines[n])
				if m == nil {
					break
				}
				quoted = append(quoted, m[1])
			}
			n--
			add(boardBlocks(quoted, depth+1, budget))
			continue
		}
		if strings.Trim(line, boardJSWhitespace) == "" {
			paragraph = false
			continue
		}
		if rows, end := boardTable(lines, n, budget); rows != nil {
			add(strings.Join(rows, "\n"))
			n = end - 1
			continue
		}
		if m := boardBullet.FindStringSubmatch(line); m != nil {
			text := m[1]
			if task := boardTask.FindStringSubmatch(text); task != nil {
				text = strings.TrimLeft(task[1], " \t")
			}
			add(boardInlineText(text))
			continue
		}
		if paragraph {
			blocks[len(blocks)-1] += " " + boardInlineText(line)
		} else {
			add(boardInlineText(line))
			paragraph = true
		}
	}
	return strings.Join(blocks, "\n")
}

var boardNewlines = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func boardRenderedText(text string, body bool) string {
	if !body {
		return boardInlineText(text)
	}
	budget := boardMaxPaddedCells
	return boardBlocks(strings.Split(boardNewlines.Replace(text), "\n"), 0, &budget)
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
