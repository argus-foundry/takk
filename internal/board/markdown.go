package board

import (
	"bytes"
	"html"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The rendered text of item bodies and fields, which annotation offsets are
// checked against. It mirrors markup.js step for step, keeping only what decides
// the text; change both together. TestRenderedTextMatchesDecide compares them.

// Match ECMAScript's whitespace and line terminators exactly: Go's \s and
// TrimSpace disagree with the page on BOM, NBSP, NEL and CRLF list endings.
const boardJSWhitespace = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

const (
	boardMaxDepth       = 8
	boardMaxInlineDepth = 16
	// Empty cells added to short rows per text.
	boardMaxPaddedCells = 1000
)

func boardTrim(text string) string { return strings.Trim(text, boardJSWhitespace) }

// A rune of 0 stands for either end of the text.
func boardSpace(r rune) bool { return r == 0 || strings.ContainsRune(boardJSWhitespace, r) }

// Fixed ranges rather than Unicode classes, whose tables differ between the
// server and each browser. Anything neither space nor punctuation is a letter.
var boardPunctuation = regexp.MustCompile(`^[!-/:-@\[-\x60{-~\x{a1}-\x{a9}\x{ab}-\x{b4}\x{b6}-\x{b9}\x{bb}-\x{bf}\x{d7}\x{f7}\x{200b}-\x{2027}\x{202a}-\x{202e}\x{2030}-\x{205e}\x{2060}-\x{2bff}\x{3001}-\x{303f}\x{fe00}-\x{fe6f}\x{ff01}-\x{ff0f}\x{ff1a}-\x{ff20}\x{ff3b}-\x{ff40}\x{ff5b}-\x{ff65}\x{1f000}-\x{1faff}]$`)

func boardPunct(r rune) bool { return r != 0 && boardPunctuation.MatchString(string(r)) }
func boardAlnum(r rune) bool { return !boardSpace(r) && !boardPunct(r) }
func boardDigit(r rune) bool { return r >= '0' && r <= '9' }
func boardWord(r rune) bool {
	return r < utf8.RuneSelf && (boardDigit(r) || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
}

var boardEntities = func() map[string]bool {
	names := map[string]bool{}
	for _, name := range strings.Fields("amp lt gt quot apos nbsp ensp emsp thinsp ndash mdash hellip lsquo rsquo ldquo rdquo laquo raquo " +
		"copy reg trade deg plusmn times divide minus micro middot bull para sect dagger euro pound yen cent frac12 frac14 frac34 sup2 sup3 " +
		"larr uarr rarr darr harr lArr rArr hArr le ge ne asymp infin sum check cross star starf") {
		names[name] = true
	}
	return names
}()

var boardEntity = regexp.MustCompile(`^&(?:#([0-9]{1,7})|#[xX]([0-9a-fA-F]{1,6})|([A-Za-z][A-Za-z0-9]{1,8}));`)

func boardEntityValue(match []string) (string, bool) {
	if match[3] != "" {
		if !boardEntities[match[3]] {
			return "", false
		}
		return html.UnescapeString(match[0]), true
	}
	digits, base := match[1], 10
	if match[2] != "" {
		digits, base = match[2], 16
	}
	code, _ := strconv.ParseInt(digits, base, 32)
	if code == 0 || !utf8.ValidRune(rune(code)) {
		return "\ufffd", true
	}
	return string(rune(code)), true
}

var (
	boardTag      = regexp.MustCompile(`^(?:<(/?)(kbd|sub|sup)>|<br ?/?>)`)
	boardEmail    = regexp.MustCompile(`^[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+$`)
	boardTitle    = regexp.MustCompile(`^(?:"[^"]*"|'[^']*'|\([^()]*\))$`)
	boardFence    = regexp.MustCompile("(?s)^( {0,3})(?:(`{3,})[^`]*|(~{3,}).*)$")
	boardFenceEnd = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})[ \t]*$")
	boardHeading  = regexp.MustCompile(`(?s)^ {0,3}#{1,6}[ \t](.*)$`)
	boardRule     = regexp.MustCompile(`^ {0,3}(?:-(?:[ \t]*-){2,}|\*(?:[ \t]*\*){2,}|_(?:[ \t]*_){2,})[ \t]*$`)
	boardSetext   = regexp.MustCompile(`^ {0,3}(?:==+|--+)[ \t]*$`)
	boardQuote    = regexp.MustCompile(`(?s)^ {0,3}> ?(.*)$`)
	boardBullet   = regexp.MustCompile(`(?s)^([ \t]*)([-*+]|[0-9]{1,9}[.)])([ \t]+)(.*)$`)
	boardTask     = regexp.MustCompile(`(?s)^\[[ xX]\](?:[ \t]|$)(.*)$`)
	boardAlert    = regexp.MustCompile(`^[ \t]*\[!(?:note|tip|important|warning|caution)\][ \t]*$`)
	boardDetails  = regexp.MustCompile(`(?s)^ {0,3}<details>[ \t]*(?:<summary>(.*)</summary>[ \t]*)?$`)
	boardEnd      = regexp.MustCompile(`^ {0,3}</details>[ \t]*$`)
	boardSummary  = regexp.MustCompile(`(?s)^ {0,3}<summary>(.*)</summary>[ \t]*$`)
	boardNote     = regexp.MustCompile(`(?s)^ {0,3}\[\^([^\]\[ \t]{1,64})\]:[ \t]*(.*)$`)
	boardRef      = regexp.MustCompile(`^ {0,3}\[([^\]\[^][^\]\[]{0,998})\]:[ \t]+(<[^<>]*>|[^ \t]+)(?:[ \t]+(?:"[^"]*"|'[^']*'|\([^()]*\)))?[ \t]*$`)
	boardRuleCell = regexp.MustCompile(`^:?-+:?$`)
	boardMarkers  = regexp.MustCompile(`^[ \t]*(?:(?:[-*+]|[0-9]{1,9}[.)])[ \t]+)+`)
)

// The same rule as SAFE_DESTINATION in markup.js, with ECMAScript's "." and "$".
var boardDestination = regexp.MustCompile("^(?:https?://(?:[^/\\\\?#]*@)?(?:\\[[0-9a-f:.]+\\]|[^/\\\\?#:@\\[\\]<>{}|^$%\"`]+)(?::[0-9]*)?(?:[/?#]|$)|mailto:[^?#])")

func boardControl(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

func boardSafeDestination(destination string) bool {
	return !strings.ContainsAny(destination, boardJSWhitespace) && !boardControl(destination) &&
		boardDestination.MatchString(asciiLower(destination))
}

func boardLocal(destination string) bool {
	return strings.HasPrefix(destination, "~/") || strings.HasPrefix(destination, "/") && !strings.HasPrefix(destination, "//")
}

// boardURL reads "url", "url 'title'" or "<a path with spaces> 'title'".
func boardURL(text string) string {
	whole := boardTrim(text)
	url, rest := whole, ""
	if strings.HasPrefix(whole, "<") && strings.Contains(whole, ">") {
		end := strings.IndexByte(whole, '>')
		url, rest = whole[1:end], boardTrim(whole[end+1:])
	} else if space := strings.IndexAny(whole, boardJSWhitespace); space >= 0 {
		url, rest = whole[:space], boardTrim(whole[space:])
	}
	if rest != "" && !boardTitle.MatchString(rest) {
		return whole
	}
	return url
}

func boardRefKey(text string) string {
	return asciiLower(strings.Join(strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(boardJSWhitespace, r) }), " "))
}

type boardReference struct {
	url  string
	used bool
}

type boardBlock struct {
	kind  byte // p, h, pre, hr, quote, list, table, details or ref
	text  string
	lines []string
	ref   *boardReference
	kids  []*boardBlock
	items [][]*boardBlock
	rows  [][]string
	// The text of the block's own inline content, once read.
	read     string
	readRows []string
	summary  bool
}

type boardFootnote struct {
	number int
	kids   []*boardBlock
}

type boardDocument struct {
	refs  map[string]*boardReference
	notes map[string]*boardFootnote
	// Footnotes in the order they were defined, and in the order they are shown.
	defined, queue []*boardFootnote
	numbered       int
	cells          int
}

func newBoardDocument() *boardDocument {
	return &boardDocument{refs: map[string]*boardReference{}, notes: map[string]*boardFootnote{}, cells: boardMaxPaddedCells}
}

// Positions of every run of backticks, by length.
func boardBacktickRuns(c []rune) map[int][]int {
	runs := map[int][]int{}
	for n := 0; n < len(c); n++ {
		if c[n] != '`' {
			continue
		}
		end := n
		for end < len(c) && c[end] == '`' {
			end++
		}
		runs[end-n] = append(runs[end-n], n)
		n = end - 1
	}
	return runs
}

// boardCodeSpan returns the width of the backtick run at n and where the run
// closing it starts, or -1.
func boardCodeSpan(c []rune, n int, runs map[int][]int) (width, closing int) {
	for n+width < len(c) && c[n+width] == '`' {
		width++
	}
	list := runs[width]
	at, _ := slices.BinarySearch(list, n+width)
	if at == len(list) {
		return width, -1
	}
	return width, list[at]
}

type boardTagMatch struct {
	name    string
	closing bool
	width   int
}

func boardTagAt(c []rune, n int) (boardTagMatch, bool) {
	match := boardTag.FindStringSubmatch(asciiLower(string(c[n:min(len(c), n+8)])))
	if match == nil {
		return boardTagMatch{}, false
	}
	name := match[2]
	if name == "" {
		name = "br"
	}
	return boardTagMatch{name, match[1] != "", len(match[0])}, true
}

type boardPairs struct {
	runs                map[int][]int
	square, round, tags map[int]int
	marks, opens        []int
}

func boardScanPairs(c []rune) boardPairs {
	pairs := boardPairs{runs: boardBacktickRuns(c), square: map[int]int{}, round: map[int]int{}, tags: map[int]int{}}
	var squares, rounds []int
	open := map[string][]int{}
	for n := 0; n < len(c); n++ {
		switch c[n] {
		case '\\':
			n++
		case '`':
			width, closing := boardCodeSpan(c, n, pairs.runs)
			if closing < 0 {
				closing = n
			}
			n = closing + width - 1
		case '[':
			squares = append(squares, n)
			pairs.opens = append(pairs.opens, n)
		case ']':
			if len(squares) == 0 {
				continue
			}
			from := squares[len(squares)-1]
			squares = squares[:len(squares)-1]
			pairs.square[from] = n
			if n+1 < len(c) && c[n+1] == '(' && !(from > 0 && c[from-1] == '!') {
				pairs.marks = append(pairs.marks, n)
			}
		case '(':
			rounds = append(rounds, n)
		case ')':
			if len(rounds) > 0 {
				pairs.round[rounds[len(rounds)-1]] = n
				rounds = rounds[:len(rounds)-1]
			}
		case '<':
			tag, ok := boardTagAt(c, n)
			if !ok || tag.name == "br" {
				continue
			}
			if !tag.closing {
				open[tag.name] = append(open[tag.name], n)
			} else if stack := open[tag.name]; len(stack) > 0 {
				pairs.tags[stack[len(stack)-1]] = n
				open[tag.name] = stack[:len(stack)-1]
			}
			n += tag.width - 1
		}
	}
	return pairs
}

func boardWithin(list []int, from, to int) bool {
	at, _ := slices.BinarySearch(list, from)
	return at < len(list) && list[at] < to
}

// boardNode is a run of inline text: a leaf holds text, others hold kids.
type boardNode struct {
	text   []string
	kids   []*boardNode
	height int
}

func (n *boardNode) write(out *strings.Builder) {
	for _, text := range n.text {
		out.WriteString(text)
	}
	for _, kid := range n.kids {
		kid.write(out)
	}
}

type boardItem struct {
	node       *boardNode
	prev, next *boardItem
}

type boardDelimiter struct {
	ch                rune
	width, count      int
	canOpen, canClose bool
	gone              bool
	index             int
	item              *boardItem
	before, after     *boardDelimiter
}

type boardSpans struct {
	c     []rune
	pairs boardPairs
	doc   *boardDocument
	soft  string
}

func (s *boardSpans) at(n int) rune {
	if n < 0 || n >= len(s.c) {
		return 0
	}
	return s.c[n]
}

func (s *boardSpans) slice(from, to int) string {
	from = min(from, len(s.c))
	return string(s.c[from:max(from, min(to, len(s.c)))])
}

// boardDunder reports the end of a lowercase word between double underscores.
func (s *boardSpans) dunder(n, hi int) int {
	end := n + 2
	for end < hi && (s.c[end] == '_' || s.c[end] >= 'a' && s.c[end] <= 'z' || boardDigit(s.c[end])) {
		end++
	}
	if end-n > 4 && s.c[end-1] == '_' && s.c[end-2] == '_' && !boardAlnum(s.at(end)) {
		return end
	}
	return 0
}

func (s *boardSpans) globSuffix(n int) bool {
	if s.at(n) == '.' {
		return boardAlnum(s.at(n + 1))
	}
	if s.at(n) != '_' && s.at(n) != '-' {
		return false
	}
	end := n + 1
	for s.at(end) == '_' || s.at(end) == '-' || boardAlnum(s.at(end)) {
		end++
	}
	return s.at(end) == '.' && boardAlnum(s.at(end+1))
}

func (s *boardSpans) flanking(n, width int, open, pending map[rune]int, slashed map[rune]bool) (canOpen, canClose bool) {
	ch, prev, next := s.c[n], s.at(n-1), s.at(n+width)
	left := !boardSpace(next) && (!boardPunct(next) || boardSpace(prev) || boardPunct(prev))
	right := !boardSpace(prev) && (!boardPunct(prev) || boardSpace(next) || boardPunct(next))
	if ch == '~' {
		if width > 2 || width == 1 && (boardAlnum(prev) && boardAlnum(next) || prev == '/') {
			return false, false
		}
		return !boardSpace(next) && !(width == 1 && next == '/'),
			!boardSpace(prev) && !(width == 1 && (next == '/' || boardDigit(next)))
	}
	canOpen, canClose = left, right
	if ch == '_' {
		canOpen = left && (!right || boardPunct(prev))
		canClose = right && (!left || boardPunct(next))
	}
	// A slash makes a marker part of a path or glob.
	if prev == '/' {
		if !(s.at(n-2) == ch && boardAlnum(next)) {
			canOpen = false
		}
		if !boardAlnum(next) && !(pending[ch] > 0 && !slashed[ch] && (ch != '*' || width > 1)) {
			canClose = false
		}
	}
	if next == '/' && (!boardAlnum(prev) || slashed[ch]) {
		canClose = false
	}
	// Wildcards in code-like text: count(*), a[*], '*', s3:*, (_, x).
	if next != 0 && strings.ContainsRune(")]},;:", next) {
		if width == 1 || prev != 0 && strings.ContainsRune("([{", prev) {
			canOpen = false
		}
		if prev != 0 && strings.ContainsRune("([{", prev) {
			canClose = false
		}
	}
	// A quoted wildcard, as in "s3:*" or "users.*".
	if width == 1 && prev != 0 && strings.ContainsRune(":.“‘", prev) && next != 0 && strings.ContainsRune("\"'”’", next) {
		canOpen = false
	}
	if (prev == '"' || prev == '\'') && next == prev {
		return false, false
	}
	if ch == '*' {
		if width == 1 {
			if boardAlnum(prev) && boardAlnum(next) {
				return false, false
			}
			if (prev == '-' || prev == '_' && open['_'] == 0) && boardAlnum(s.at(n-2)) {
				return false, false
			}
		} else if boardDigit(prev) && boardDigit(next) {
			return false, false
		} else if boardAlnum(prev) && boardDigit(next) {
			// An exponent such as x**2, unless the number is itself bold, as in v**4**.
			end := n + width
			for boardDigit(s.at(end)) {
				end++
			}
			if s.at(end) != '*' || s.at(end+1) != '*' {
				canOpen = false
				if pending['*'] == 0 {
					canClose = false
				}
			}
		}
	} else {
		// The _ after a wildcard, as in test_*_spec.
		if prev == '*' && open['*'] == 0 && (boardAlnum(s.at(n-2)) || s.at(n-2) == '_') {
			canOpen = false
		}
		if next == '(' || next == '.' && boardAlnum(s.at(n+width+1)) {
			canClose = false
		}
		if prev == '.' && boardAlnum(s.at(n-2)) {
			canOpen = false
		}
	}
	return canOpen, canClose
}

// boardEmphasis pairs delimiters and returns the resulting nodes.
func boardEmphasis(head *boardItem, delimiters []*boardDelimiter) []*boardNode {
	for n, d := range delimiters {
		d.index = n
		if n > 0 {
			d.before, delimiters[n-1].after = delimiters[n-1], d
		}
	}
	type key struct {
		ch      rune
		canOpen bool
		width   int
	}
	bottom := map[key]int{}
	floor := -1
	unlist := func(d *boardDelimiter) {
		if d.before != nil {
			d.before.after = d.after
		}
		if d.after != nil {
			d.after.before = d.before
		}
		d.gone = true
	}
	unlink := func(item *boardItem) {
		item.prev.next = item.next
		if item.next != nil {
			item.next.prev = item.prev
		}
	}
	for _, closer := range delimiters {
		if closer.gone || !closer.canClose {
			continue
		}
		for closer.count > 0 {
			k := key{closer.ch, closer.canOpen, closer.width % 3}
			if closer.ch == '~' {
				k.width = closer.width
			}
			limit := floor
			if at, ok := bottom[k]; ok {
				limit = max(limit, at)
			}
			opener := closer.before
			for ; opener != nil && opener.index > limit; opener = opener.before {
				if opener.ch != closer.ch || !opener.canOpen {
					continue
				}
				if closer.ch == '~' {
					if opener.width == closer.width {
						break
					}
					continue
				}
				if (opener.canClose || closer.canOpen) && (opener.width+closer.width)%3 == 0 && !(opener.width%3 == 0 && closer.width%3 == 0) {
					continue
				}
				break
			}
			if opener == nil || opener.index <= limit {
				bottom[k] = -1
				if closer.before != nil {
					bottom[k] = closer.before.index
				}
				break
			}
			height := 0
			for item := opener.item.next; item != closer.item; item = item.next {
				height = max(height, item.node.height)
			}
			// Too deep: leave it as text and never look behind this point again.
			if height+1 > boardMaxInlineDepth {
				floor = closer.index
				break
			}
			use := 1
			if closer.ch == '~' {
				use = closer.count
			} else if opener.count >= 2 && closer.count >= 2 {
				use = 2
			}
			node := &boardNode{height: height + 1}
			for item := opener.item.next; item != closer.item; item = item.next {
				node.kids = append(node.kids, item.node)
			}
			wrapped := &boardItem{node, opener.item, closer.item}
			opener.item.next, closer.item.prev = wrapped, wrapped
			for inner := opener.after; inner != closer; inner = inner.after {
				inner.gone = true
			}
			opener.after, closer.before = closer, opener
			for _, d := range []*boardDelimiter{opener, closer} {
				d.count -= use
				d.item.node.text = []string{strings.Repeat(string(d.ch), d.count)}
				if d.count == 0 {
					unlink(d.item)
					unlist(d)
				}
			}
		}
		if closer.count > 0 && !closer.canOpen && !closer.gone {
			unlist(closer)
		}
	}
	var nodes []*boardNode
	for item := head.next; item != nil; item = item.next {
		nodes = append(nodes, item.node)
	}
	return nodes
}

// spans reads c[lo:hi].
func (s *boardSpans) spans(lo, hi, depth int, inLink bool) []*boardNode {
	head := &boardItem{}
	tail := head
	// A buffer, so that trimming a line end does not copy the paragraph.
	var plain bytes.Buffer
	// Openers seen, and how many marker characters are still waiting to close.
	open, pending := map[rune]int{}, map[rune]int{}
	// Whether an opener stood before a slash, as the first marker of a glob does.
	slashed := map[rune]bool{}
	var delimiters []*boardDelimiter
	push := func(node *boardNode) *boardItem {
		item := &boardItem{node: node, prev: tail}
		tail.next, tail = item, item
		return item
	}
	flush := func() {
		if plain.Len() > 0 {
			push(&boardNode{text: []string{plain.String()}})
			plain.Reset()
		}
	}
	add := func(text string) *boardItem {
		flush()
		return push(&boardNode{text: []string{text}})
	}
	literal := func(from, to int) { plain.WriteString(s.slice(from, to)) }
	trimPlain := func() {
		plain.Truncate(len(bytes.TrimRight(plain.Bytes(), " \t")))
	}
	inner := func(from, to int, link bool) []*boardNode {
		if depth < boardMaxInlineDepth {
			return s.spans(from, to, depth+1, link)
		}
		return []*boardNode{{text: []string{s.slice(from, to)}}}
	}
	wrap := func(kids []*boardNode) {
		height := 0
		for _, kid := range kids {
			height = max(height, kid.height)
		}
		flush()
		push(&boardNode{kids: kids, height: height + 1})
	}
	// A link or image starting with the [ at n. Returns where to carry on.
	linkAt := func(n int, image bool) int {
		if inLink && !image {
			return 0
		}
		closing, ok := s.pairs.square[n]
		start := n
		if image {
			start = n - 1
		}
		if !ok || closing >= hi || closing == n+1 && !image {
			return 0
		}
		var url string
		var end int
		if paren, ok := s.pairs.round[closing+1]; ok && s.at(closing+1) == '(' && paren < hi {
			if boardWithin(s.pairs.marks, n+1, closing) {
				return 0
			}
			end = paren + 1
			url = boardURL(s.slice(closing+2, end-1))
			local := image && boardLocal(url) && !boardControl(url)
			if !boardSafeDestination(url) && !local {
				literal(start, end)
				return end
			}
		} else {
			if len(s.doc.refs) == 0 || closing-n > 1000 || boardWithin(s.pairs.opens, n+1, closing) {
				return 0
			}
			label := s.slice(n+1, closing)
			end = closing + 1
			if second, ok := s.pairs.square[closing+1]; ok && s.at(closing+1) == '[' && second < hi {
				if second-closing > 1000 {
					return 0
				}
				if second > closing+2 {
					label = s.slice(closing+2, second)
				}
				end = second + 1
			}
			ref := s.doc.refs[boardRefKey(label)]
			if ref == nil {
				return 0
			}
			ref.used = true
			// Never the definition's address: that would repeat one long line at
			// every use.
			url = "image"
		}
		if image {
			if closing > n+1 {
				url = s.slice(n+1, closing)
			}
			add(url)
			return end
		}
		wrap(inner(n+1, closing, true))
		return end
	}
	for n := lo; n < hi; n++ {
		ch, prev := s.c[n], s.at(n-1)
		switch {
		case ch == '\\':
			var next rune
			if n+1 < hi {
				next = s.c[n+1]
			}
			switch {
			case next == '\n':
				add("\n")
				n++
			case next > ' ' && next < 0x7f && !boardWord(next):
				plain.WriteRune(next)
				n++
			default:
				plain.WriteRune(ch)
			}
			continue
		case ch == '\n':
			hard := prev == ' ' && s.at(n-2) == ' '
			trimPlain()
			if hard {
				add("\n")
			} else {
				plain.WriteString(s.soft)
			}
			continue
		case ch == '`':
			width, closing := boardCodeSpan(s.c, n, s.pairs.runs)
			if closing < 0 || closing+width > hi {
				literal(n, n+width)
				n += width - 1
				continue
			}
			code := strings.ReplaceAll(s.slice(n+width, closing), "\n", " ")
			// The padding that lets a span start or end with a backtick.
			if len(code) > 2 && code[0] == ' ' && code[len(code)-1] == ' ' && (code[1] == '`' || code[len(code)-2] == '`') {
				code = code[1 : len(code)-1]
			}
			add(code)
			n = closing + width - 1
			continue
		case ch == '<':
			tag, ok := boardTagAt(s.c, n)
			if ok && tag.name == "br" && n+tag.width <= hi {
				add("\n")
				n += tag.width - 1
				continue
			}
			if closing, paired := s.pairs.tags[n]; ok && !tag.closing && paired && closing+tag.width+1 <= hi {
				wrap(inner(n+tag.width, closing, inLink))
				n = closing + tag.width
				continue
			}
			end := n + 1
			for end < hi && end-n <= 2048 && s.c[end] != '>' && s.c[end] != '<' && !boardSpace(s.c[end]) {
				end++
			}
			if s.at(end) == '>' && end < hi && !inLink {
				target := s.slice(n+1, end)
				url := target
				if boardEmail.MatchString(target) {
					url = "mailto:" + target
				}
				if boardSafeDestination(url) {
					add(target)
					n = end
					continue
				}
			}
			plain.WriteRune(ch)
			continue
		case ch == '&':
			if match := boardEntity.FindStringSubmatch(s.slice(n, min(hi, n+12))); match != nil {
				if value, ok := boardEntityValue(match); ok {
					plain.WriteString(value)
					n += len(match[0]) - 1
					continue
				}
			}
			plain.WriteRune(ch)
			continue
		case ch == '!' && s.at(n+1) == '[' && n+1 < hi:
			if end := linkAt(n+1, true); end > 0 {
				n = end - 1
				continue
			}
			plain.WriteRune(ch)
			continue
		case ch == '[':
			closing, ok := s.pairs.square[n]
			if s.at(n+1) == '^' && ok && closing < hi && closing-n <= 66 {
				if note := s.doc.notes[s.slice(n+2, closing)]; note != nil {
					if note.number == 0 {
						s.doc.numbered++
						note.number = s.doc.numbered
						s.doc.queue = append(s.doc.queue, note)
					}
					add(strconv.Itoa(note.number))
					n = closing
					continue
				}
			}
			if end := linkAt(n, false); end > 0 {
				n = end - 1
				continue
			}
			plain.WriteRune(ch)
			continue
		}
		if ch == '*' && s.at(n+1) != '*' && prev != '*' && s.globSuffix(n+1) {
			end := n + 1
			for end < hi && (s.c[end] == '_' || s.c[end] == '-' || s.c[end] == '.' || boardAlnum(s.c[end])) {
				end++
			}
			literal(n, end)
			n = end - 1
			continue
		}
		if ch == '*' || ch == '_' || ch == '~' {
			width := 1
			for n+width < hi && s.c[n+width] == ch {
				width++
			}
			if ch == '_' && width == 2 && !boardAlnum(prev) && prev != '_' {
				if end := s.dunder(n, hi); end > 0 {
					literal(n, end)
					n = end - 1
					continue
				}
			}
			if canOpen, canClose := s.flanking(n, width, open, pending, slashed); canOpen || canClose {
				item := add(strings.Repeat(string(ch), width))
				delimiters = append(delimiters, &boardDelimiter{ch: ch, width: width, count: width, canOpen: canOpen, canClose: canClose, item: item})
				if canOpen {
					open[ch]++
					if s.at(n+width) == '/' {
						slashed[ch] = true
					}
				}
				if canClose && pending[ch] > 0 {
					pending[ch] = max(0, pending[ch]-width)
				} else if canOpen {
					pending[ch] += width
				}
			} else {
				literal(n, n+width)
			}
			n += width - 1
			continue
		}
		// Addresses and paths are read whole, so their characters are never markers.
		if (ch == 'h' || ch == 'w') && !boardWord(prev) && (prev != '_' || open['_'] > 0) {
			start := s.slice(n, n+8)
			www := ch == 'w' && strings.HasPrefix(start, "www.") && (n == lo || boardSpace(prev) || strings.ContainsRune("(*_~", prev))
			lower := asciiLower(start)
			if www || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
				end := n
				for end < hi && !boardSpace(s.c[end]) && !strings.ContainsRune("<>\"'`", s.c[end]) {
					end++
				}
				end = s.urlEnd(n, end, pending)
				literal(n, end)
				n = end - 1
				continue
			}
		}
		if ch == '/' || ch == '~' && s.at(n+1) == '/' {
			if n == lo || boardSpace(prev) || strings.ContainsRune("([{*_~\"'", prev) {
				end := n
				if prev == '"' || prev == '\'' {
					for end < hi && s.c[end] != prev && !strings.ContainsRune("\n<>`", s.c[end]) {
						end++
					}
					if s.at(end) != prev {
						end = n
					}
				}
				if end == n {
					for end < hi && !boardSpace(s.c[end]) && !strings.ContainsRune("<>\"'`*", s.c[end]) {
						end++
					}
					for unclosed := maps.Clone(pending); end > n+1 && unclosed[s.c[end-1]] > 0; end-- {
						unclosed[s.c[end-1]]--
					}
				}
				literal(n, end)
				n = end - 1
				continue
			}
		}
		plain.WriteRune(ch)
	}
	flush()
	return boardEmphasis(head, delimiters)
}

// Sentence punctuation, unbalanced brackets and closing emphasis are not part
// of an address.
func (s *boardSpans) urlEnd(from, end int, pending map[rune]int) int {
	unclosed := maps.Clone(pending)
	excess := map[rune]int{')': 0, ']': 0, '}': 0}
	closers := map[rune]rune{'(': ')', '[': ']', '{': '}'}
	for _, r := range s.c[from:end] {
		if _, ok := excess[r]; ok {
			excess[r]++
		} else if closer, ok := closers[r]; ok {
			excess[closer]--
		}
	}
	for ; end > from; end-- {
		last := s.c[end-1]
		if excess[last] > 0 {
			excess[last]--
		} else if unclosed[last] > 0 {
			unclosed[last]--
		} else if !strings.ContainsRune(".,!?:;", last) {
			break
		}
	}
	return end
}

// boardInlineRead returns the text of one run of inline Markdown.
func boardInlineRead(source string, doc *boardDocument, soft string) string {
	c := []rune(source)
	for len(c) > 0 && strings.ContainsRune(" \t\n", c[len(c)-1]) {
		c = c[:len(c)-1]
	}
	s := &boardSpans{c, boardScanPairs(c), doc, soft}
	var out strings.Builder
	for _, node := range s.spans(0, len(c), 0, false) {
		node.write(&out)
	}
	return out.String()
}

func boardBlank(line string) bool { return boardTrim(line) == "" }

// Columns of leading space, with tab stops every four.
func boardIndent(line string) int {
	column := 0
	for _, ch := range line {
		switch ch {
		case ' ':
			column++
		case '\t':
			column += 4 - column%4
		default:
			return column
		}
	}
	return column
}

func boardDedent(line string, columns int) string {
	column, n := 0, 0
	for ; n < len(line) && column < columns; n++ {
		if line[n] == ' ' {
			column++
		} else if line[n] == '\t' {
			column += 4 - column%4
		} else {
			break
		}
	}
	return strings.Repeat(" ", max(0, column-columns)) + line[n:]
}

func boardHeadingText(text string) string {
	trimmed := strings.TrimRight(text, " \t")
	open := strings.TrimRight(trimmed, "#")
	if len(open) < len(trimmed) && (open == "" || strings.HasSuffix(open, " ") || strings.HasSuffix(open, "\t")) {
		text = open
	}
	return boardTrim(text)
}

// boardCells splits a pipe table line, or returns nil without a dividing pipe.
func boardCells(line string) []string {
	c := []rune(boardTrim(line))
	runs := boardBacktickRuns(c)
	parts := []string{""}
	var part strings.Builder
	for n := 0; n < len(c); n++ {
		switch {
		case c[n] == '\\' && n+1 < len(c) && c[n+1] == '|':
			part.WriteByte('|')
			n++
		case c[n] == '\\' && n+1 < len(c) && c[n+1] == '`':
			part.WriteString("\\`")
			n++
		case c[n] == '`':
			width, closing := boardCodeSpan(c, n, runs)
			if closing < 0 {
				closing = n
			}
			part.WriteString(strings.ReplaceAll(string(c[n:closing+width]), `\|`, "|"))
			n = closing + width - 1
		case c[n] == '|':
			parts[len(parts)-1] = part.String()
			part.Reset()
			parts = append(parts, "")
		default:
			part.WriteRune(c[n])
		}
	}
	if len(parts) < 2 {
		return nil
	}
	parts[len(parts)-1] = part.String()
	if c[0] == '|' {
		parts = parts[1:]
	}
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	for n := range parts {
		parts[n] = boardTrim(parts[n])
	}
	return parts
}

// boardTable returns the table starting at line n and the line after it.
func boardTable(lines []string, n int, doc *boardDocument) (*boardBlock, int) {
	head := boardCells(lines[n])
	if len(head) == 0 || boardBullet.MatchString(lines[n]) || n+1 >= len(lines) {
		return nil, n
	}
	rule := boardCells(lines[n+1])
	if len(rule) != len(head) || slices.ContainsFunc(rule, func(c string) bool { return !boardRuleCell.MatchString(c) }) {
		return nil, n
	}
	width := len(head)
	table := &boardBlock{kind: 't', rows: [][]string{head}}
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
		for ; len(row) < width && doc.cells > 0; doc.cells-- {
			row = append(row, "")
		}
		table.rows = append(table.rows, row)
	}
	return table, end
}

// Where each <details> line ends, skipping lines inside fenced code.
func boardDetailsEnds(lines []string) map[int]int {
	ends := map[int]int{}
	var open []int
	// The open fence and, when it began on a list marker's line, its column.
	marker, column := "", 0
	for n, line := range lines {
		if marker != "" {
			// Leaving the list item ends its fence.
			if boardBlank(line) || boardIndent(line) >= column {
				rest := strings.TrimLeft(line, boardJSWhitespace)
				if end := boardFenceEnd.FindStringSubmatch(rest); boardIndent(line) <= column+3 && end != nil && strings.HasPrefix(end[1], marker) {
					marker = ""
				}
				continue
			}
			marker = ""
		}
		lower := asciiLower(line)
		items := boardMarkers.FindString(line)
		column = len(items)
		if fence := boardFence.FindStringSubmatch(line[len(items):]); fence != nil {
			marker = fence[2] + fence[3]
		} else if boardDetails.MatchString(lower) {
			open = append(open, n)
		} else if boardEnd.MatchString(lower) && len(open) > 0 {
			ends[open[len(open)-1]] = n
			open = open[:len(open)-1]
		}
	}
	return ends
}

// boardContinuation gathers the lines from n that belong under a marker.
func boardContinuation(lines []string, n, base, strip int, into []string) ([]string, int) {
	for n < len(lines) {
		next := n
		for next < len(lines) && boardBlank(lines[next]) {
			next++
		}
		if next == len(lines) || boardIndent(lines[next]) <= base {
			break
		}
		for ; n < next; n++ {
			into = append(into, "")
		}
		into = append(into, boardDedent(lines[n], min(boardIndent(lines[n]), strip)))
		n++
	}
	return into, n
}

func boardOrdered(marker string) bool { return boardDigit(rune(marker[0])) }

func boardList(lines []string, n, depth int, doc *boardDocument) (*boardBlock, int) {
	match := boardBullet.FindStringSubmatch(lines[n])
	base, ordered := boardIndent(match[1]), boardOrdered(match[2])
	list := &boardBlock{kind: 'l'}
	end := n
	for match != nil {
		spaces := len(match[3])
		if spaces > 4 {
			spaces = 1
		}
		strip := base + len(match[2]) + spaces
		text := match[4]
		if task := boardTask.FindStringSubmatch(text); task != nil {
			text = task[1]
		}
		content := []string{strings.TrimLeft(text, " \t")}
		content, end = boardContinuation(lines, end+1, base, strip, content)
		list.items = append(list.items, boardBlocks(content, depth+1, doc))
		next := end
		for next < len(lines) && boardBlank(lines[next]) {
			next++
		}
		match = nil
		if next < len(lines) && !boardRule.MatchString(lines[next]) {
			match = boardBullet.FindStringSubmatch(lines[next])
		}
		if match != nil && (boardIndent(match[1]) != base || boardOrdered(match[2]) != ordered) {
			match = nil
		}
		if match != nil {
			end = next
		}
	}
	return list, end
}

// boardBlocks builds the block tree, collecting definitions in doc.
func boardBlocks(lines []string, depth int, doc *boardDocument) []*boardBlock {
	var nodes []*boardBlock
	var paragraph *boardBlock
	ends := boardDetailsEnds(lines)
	block := func(node *boardBlock) {
		nodes = append(nodes, node)
		paragraph = nil
	}
	for n := 0; n < len(lines); n++ {
		line := lines[n]
		if boardBlank(line) {
			paragraph = nil
			continue
		}
		if paragraph == nil && boardIndent(line) >= 4 {
			content := []string{boardDedent(line, 4)}
			for next := n + 1; next < len(lines); next++ {
				if boardBlank(lines[next]) {
					continue
				}
				if boardIndent(lines[next]) < 4 {
					break
				}
				for n++; n < next; n++ {
					content = append(content, boardDedent(lines[n], 4))
				}
				content = append(content, boardDedent(lines[n], 4))
			}
			block(&boardBlock{kind: 'c', text: strings.Join(content, "\n")})
			continue
		}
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
			block(&boardBlock{kind: 'c', text: strings.Join(content, "\n")})
			continue
		}
		if m := boardHeading.FindStringSubmatch(line); m != nil {
			block(&boardBlock{kind: 'h', text: boardHeadingText(m[1])})
			continue
		}
		if paragraph != nil && boardSetext.MatchString(line) {
			paragraph.kind, paragraph.text = 'h', boardTrim(strings.Join(paragraph.lines, "\n"))
			paragraph = nil
			continue
		}
		if boardRule.MatchString(line) {
			block(&boardBlock{kind: 'r'})
			continue
		}
		if depth < boardMaxDepth {
			if boardQuote.MatchString(line) {
				var quoted []string
				for ; n < len(lines); n++ {
					m := boardQuote.FindStringSubmatch(lines[n])
					if m == nil {
						break
					}
					quoted = append(quoted, m[1])
				}
				n--
				if boardAlert.MatchString(asciiLower(quoted[0])) {
					quoted = quoted[1:]
				}
				block(&boardBlock{kind: 'q', kids: boardBlocks(quoted, depth+1, doc)})
				continue
			}
			if end, ok := ends[n]; ok {
				if m := boardDetails.FindStringSubmatchIndex(asciiLower(line)); m != nil {
					node := &boardBlock{kind: 'd'}
					from := n + 1
					if m[2] >= 0 {
						node.summary, node.text = true, line[m[2]:m[3]]
					} else {
						next := from
						for next < end && boardBlank(lines[next]) {
							next++
						}
						if next < end {
							if found := boardSummary.FindStringSubmatchIndex(asciiLower(lines[next])); found != nil {
								node.summary, node.text = true, lines[next][found[2]:found[3]]
								from = next + 1
							}
						}
					}
					node.kids = boardBlocks(lines[from:end], depth+1, doc)
					block(node)
					n = end
					continue
				}
			}
			if boardBullet.MatchString(line) {
				list, end := boardList(lines, n, depth, doc)
				block(list)
				n = end - 1
				continue
			}
			if m := boardNote.FindStringSubmatch(line); m != nil && doc.notes[m[1]] == nil {
				note := &boardFootnote{}
				doc.notes[m[1]] = note
				doc.defined = append(doc.defined, note)
				content, end := boardContinuation(lines, n+1, 1, 4, []string{m[2]})
				note.kids = boardBlocks(content, depth+1, doc)
				paragraph = nil
				n = end - 1
				continue
			}
		}
		if table, end := boardTable(lines, n, doc); table != nil {
			block(table)
			n = end - 1
			continue
		}
		if m := boardRef.FindStringSubmatch(line); m != nil {
			key, url := boardRefKey(m[1]), m[2]
			if strings.HasPrefix(url, "<") && strings.HasSuffix(url, ">") {
				url = url[1 : len(url)-1]
			}
			if doc.refs[key] == nil && boardSafeDestination(url) {
				ref := &boardReference{url: url}
				doc.refs[key] = ref
				// Shown as its own line unless something links to it.
				block(&boardBlock{kind: 'f', ref: ref, text: boardTrim(line)})
				continue
			}
		}
		content := strings.TrimLeft(line, " \t")
		if paragraph != nil {
			paragraph.lines = append(paragraph.lines, content)
		} else {
			paragraph = &boardBlock{kind: 'p', lines: []string{content}}
			nodes = append(nodes, paragraph)
		}
	}
	return nodes
}

// Reads the inline text of every block, in the order it appears.
func boardReadInline(nodes []*boardBlock, doc *boardDocument) {
	read := func(text string) string { return boardInlineRead(text, doc, " ") }
	for _, node := range nodes {
		switch node.kind {
		case 'p':
			node.read = read(strings.Join(node.lines, "\n"))
		case 'h':
			node.read = read(node.text)
		case 't':
			for _, row := range node.rows {
				cells := make([]string, len(row))
				for n, cell := range row {
					cells[n] = read(cell)
				}
				node.readRows = append(node.readRows, strings.Join(cells, "\t"))
			}
		case 'l':
			for _, item := range node.items {
				boardReadInline(item, doc)
			}
		case 'd':
			if node.summary {
				node.read = read(boardTrim(node.text))
			}
			boardReadInline(node.kids, doc)
		default:
			boardReadInline(node.kids, doc)
		}
	}
}

func boardBlockText(node *boardBlock) string {
	switch node.kind {
	case 'p', 'h':
		return node.read
	case 'c', 'f':
		return node.text
	case 't':
		return strings.Join(node.readRows, "\n")
	case 'q':
		return boardJoin(node.kids, nil)
	case 'd':
		var parts []string
		if node.summary {
			parts = []string{node.read}
		}
		return boardJoin(node.kids, parts)
	case 'l':
		items := make([]string, len(node.items))
		for n, item := range node.items {
			items[n] = boardJoin(item, nil)
		}
		return strings.Join(items, "\n")
	}
	return ""
}

// boardJoin adds the text of each shown block to parts and joins them.
func boardJoin(nodes []*boardBlock, parts []string) string {
	for _, node := range nodes {
		if node.kind != 'f' || !node.ref.used {
			parts = append(parts, boardBlockText(node))
		}
	}
	return strings.Join(parts, "\n")
}

var boardNewlines = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func boardRenderedText(text string, body bool) string {
	text = boardNewlines.Replace(text)
	doc := newBoardDocument()
	if !body {
		return boardInlineRead(text, doc, "\n")
	}
	nodes := boardBlocks(strings.Split(text, "\n"), 0, doc)
	boardReadInline(nodes, doc)
	// Footnotes go last: the referenced ones by number, then any others.
	for n := 0; n < len(doc.queue); n++ {
		boardReadInline(doc.queue[n].kids, doc)
	}
	for _, note := range doc.defined {
		if note.number != 0 {
			continue
		}
		doc.numbered++
		note.number = doc.numbered
		doc.queue = append(doc.queue, note)
		for n := len(doc.queue) - 1; n < len(doc.queue); n++ {
			boardReadInline(doc.queue[n].kids, doc)
		}
	}
	out := boardJoin(nodes, nil)
	if len(doc.queue) == 0 {
		return out
	}
	notes := make([]string, len(doc.queue))
	for n, note := range doc.queue {
		notes[n] = boardJoin(note.kids, nil)
	}
	shown := slices.ContainsFunc(nodes, func(node *boardBlock) bool { return node.kind != 'f' || !node.ref.used })
	if shown {
		out += "\n"
	}
	return out + strings.Join(notes, "\n")
}
