package board

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"os/exec"
	"strings"
	"testing"
)

// Annotation anchors are checked against the server's projection, so it must
// match the text the Decide page renders character for character.
func TestRenderedTextMatchesDecide(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	fragments := []string{
		"a", " b", "  ", "\t", "\u00a0", "é😀", "\n", "\n", "\n", "\r\n", "|", "|", " | ", `\|`, "|---|---|", ":-:", "---",
		"`", "```", "~~~", "**", "~~", "~", "*", "_", "#", "## ", ">", "> ", "- ", "* ", "+ ", "1. ", "3. ", "[ ] ", "[x] ",
		"[", "]", "(", ")", "](", "https://example.test/a", "mailto:x@example.test", "javascript:x", "https://", "http:// x", "/tmp/a.png", "<b>", "!",
		"%", "${H}", "@", ":99", "\\", "<", "{",
		"__", "***", "``", " ~", "&amp;", "&#65;", "&nope;", "&", "<kbd>", "</kbd>", "<sub>", "</sub>", "<br>", "<br/>",
		"<details>", "</details>", "<summary>", "</summary>", "<details><summary>s</summary>", "![", "](/tmp/i.png)", "![a](b.png)",
		"[^1]", "[^1]: ", "[r]", "[r]: https://example.test/r", "[r]: nope", "> [!NOTE]", "===", "    ", "      ", "1) ",
		"www.example.test/x", "🫩", "🛘", "⚠️", "httpſ://x", "- ```", "(*)", ":*\"", "**4**", "**/a*/", "“*”", "'*'", "/**", "**/", "a@example.test", "~/a_b", "*.go", "_test.go", "/", ".", "__init__", "\n\n", "  \n", "\\\n", "\"",
	}
	random := rand.New(rand.NewPCG(1, 2))
	sources := []string{
		"", "a\n\n---\n\nb", "x\n| a | b |\n|--|--|\n| 1 |\n/tmp/a", "> q\n>\n> - [x] done", "```\ncode\n  ```\nafter",
		"[l](https://example.test/(a)) [m](javascript:x) `[n](https://example.test)`",
	}
	for _, destination := range []string{
		"https://example.test/100%", "https://example.test/a%zz", "https://example.test/#50%", "https://{host}/x",
		"https://${HOST}/x", `https://a\b`, "https://<host>/x", "https://a:99999/", "https://1.2.3.999/", "https://xn--/",
		"https://user@example.test:8080?q=1", "https://[::1]/x", "https://ex\u00e4mple.test", "https:///path", "mailto:?x", "HTTP://A",
	} {
		sources = append(sources, "[l]("+destination+") then")
	}
	// Past the padding budget, short rows stay short on both sides.
	wide := strings.Repeat("a|", 300) + "\n" + strings.Repeat("-|", 300) + "\n" + strings.Repeat("|\n", 20)
	sources = append(sources, wide, wide+"\n> "+strings.ReplaceAll(wide, "\n", "\n> "),
		"# a"+strings.Repeat(" ", 2000)+"x ##  ", "## ##", "### a#", "- [x]   spaced")
	for range 6000 {
		var source strings.Builder
		for range random.IntN(40) {
			source.WriteString(fragments[random.IntN(len(fragments))])
		}
		sources = append(sources, source.String())
	}
	input, err := json.Marshal(sources)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), node, "../../e2e/rendered-text.cjs")
	command.Stdin = bytes.NewReader(input)
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	var page []struct{ Body, Field string }
	if err := json.Unmarshal(output, &page); err != nil {
		t.Fatal(err)
	}
	failures := 0
	for n, source := range sources {
		for _, check := range []struct {
			name string
			body bool
			want string
		}{{"body", true, page[n].Body}, {"field", false, page[n].Field}} {
			if got := boardRenderedText(source, check.body); got != check.want {
				t.Errorf("%s %q: server %q, page %q", check.name, source, got, check.want)
				failures++
			}
		}
		if failures > 5 {
			t.FailNow()
		}
	}
}
