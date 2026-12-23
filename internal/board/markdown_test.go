package board

import (
	"strings"
	"testing"
	"time"
)

// The same runs the page is timed on: linear work takes milliseconds here and
// quadratic work takes far longer than the limit.
func TestRenderedTextStaysResponsive(t *testing.T) {
	const size = 100000
	run := func(unit string) string { return strings.Repeat(unit, size/len(unit)+1)[:size] }
	nest := func(open, closing string) string {
		n := size / (len(open) + len(closing))
		return strings.Repeat(open, n) + strings.Repeat(closing, n)
	}
	sources := []string{run("*a ") + run("a* "), nest("[", "]"), nest("[a](", ")"), nest("<kbd>", "</kbd>"),
		nest("<details>\n", "</details>\n"), "[r]: https://x.test\n" + nest("[", "]"), "[^a]: x\n" + run("[^a]"), "x@" + run("a."),
		"- a\n" + strings.Repeat("\n", size) + "b", run("a|") + "\n" + run("-|")}
	for _, unit := range []string{"*", "_", "~", "[", "]", ">", "`", "<", "&", "![", "*a ", "a_ ", "*a_ ", "a* _b ", "*a **b ", "__a", "[a](",
		"<kbd>", "- ", "> ", "<details>\n", "[^1]: a\n", "a\n===\n", "a\n", "a.", "a@", "*_a", "https://", "/a_ ", "\"/ ", "\\", "a|"} {
		sources = append(sources, run(unit))
	}
	for _, source := range sources {
		start := time.Now()
		boardRenderedText(source, true)
		boardRenderedText(source, false)
		if spent := time.Since(start); spent > 5*time.Second {
			t.Errorf("%.40q... took %v", source, spent)
		}
	}
}
