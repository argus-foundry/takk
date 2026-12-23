//go:build e2e

package e2e

import (
	"os"
	"testing"
)

func TestFullMarkdownInBrowsers(t *testing.T) {
	requireChromium(t)
	sample, err := os.ReadFile("testdata/markdown-sample.md")
	check(t, err)
	for _, browser := range []string{"chromium", "webkit"} {
		t.Run(browser, func(t *testing.T) {
			input := decision("Does all of this render?")
			input["body"] = string(sample)
			f, launch := localFilesHost(t, input)
			runBrowser(t, f, "markdown-full.cjs", args{
				"browser": browser, "desktop": launch(), "mobile": launch(),
				"markdown": "---\ntitle: Sample\n---\n" + string(sample),
			})
		})
	}
}
