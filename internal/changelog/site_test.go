// Package changelog renders CHANGELOG.md into the product site's changelog page.
//
// The site is served from docs/ and cannot read files outside it, so the page is
// generated and checked in. TestSitePage fails when it is out of date; run
// `make site-changelog` to rewrite it. Only tests use this package.
package changelog

import (
	"flag"
	"fmt"
	"html"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/brand"
)

var update = flag.Bool("update", false, "rewrite docs/changelog.html from CHANGELOG.md")

const (
	source = "../../CHANGELOG.md"
	page   = "../../docs/changelog.html"
)

func TestSitePage(t *testing.T) {
	markdown, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	want, err := render(string(markdown))
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(page, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatal("docs/changelog.html does not match CHANGELOG.md: run make site-changelog")
	}
}

func TestRender(t *testing.T) {
	got, err := render("# Changelog\n\nIntro <b>.\n\n## [Unreleased]\n\n## [1.0.0] - 2026-01-02\n\n### Fixed\n\n- Use `a<b` and **bold**. [#1](https://example.com/1)\n\n[1.0.0]: https://example.com/v1\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<p>Intro &lt;b&gt;.</p>",
		`<h2 id="unreleased">Unreleased</h2>`,
		`<h2 id="v1.0.0"><a href="https://example.com/v1">1.0.0</a> <time datetime="2026-01-02">2026-01-02</time></h2>`,
		"<h3>Fixed</h3>\n<ul>\n<li>Use <code>a&lt;b</code> and <strong>bold</strong>. <a href=\"https://example.com/1\">#1</a></li>\n</ul>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if _, err := render("1. numbered lists are not supported\n"); err == nil {
		t.Error("unsupported Markdown must be an error, not dropped or mangled")
	}
}

var (
	reference   = regexp.MustCompile(`^\[([^\]]+)\]:\s+(\S+)$`)
	release     = regexp.MustCompile(`^## \[([^\]]+)\](?: - (\d{4}-\d{2}-\d{2}))?$`)
	unsupported = regexp.MustCompile("^(\\s|\\d+\\.|[*+>|#]|```)")
	link        = regexp.MustCompile(`\[([^\]]+)\]\((https://[^)\s]+)\)`)
	code        = regexp.MustCompile("`([^`]+)`")
	bold        = regexp.MustCompile(`\*\*([^*]+)\*\*`)
)

func inline(text string) string {
	text = html.EscapeString(text)
	text = link.ReplaceAllString(text, `<a href="$2">$1</a>`)
	text = code.ReplaceAllString(text, `<code>$1</code>`)
	return bold.ReplaceAllString(text, `<strong>$1</strong>`)
}

// render accepts the Markdown that the changelog uses: one title, release and
// group headings, one-line paragraphs and bullets, and reference links.
func render(markdown string) (string, error) {
	lines := strings.Split(markdown, "\n")
	links := map[string]string{}
	for _, line := range lines {
		if m := reference.FindStringSubmatch(line); m != nil {
			links[m[1]] = m[2]
		}
	}
	var body strings.Builder
	list := false
	for number, line := range lines {
		item, bullet := strings.CutPrefix(line, "- ")
		if list && !bullet {
			body.WriteString("</ul>\n")
			list = false
		}
		switch {
		case line == "" || strings.HasPrefix(line, "# ") || reference.MatchString(line):
		case bullet:
			if !list {
				body.WriteString("<ul>\n")
				list = true
			}
			fmt.Fprintf(&body, "<li>%s</li>\n", inline(item))
		case release.MatchString(line):
			m := release.FindStringSubmatch(line)
			version, date := html.EscapeString(m[1]), m[2]
			id := "v" + version
			if date == "" {
				id = strings.ToLower(version)
			}
			title := version
			if url := links[m[1]]; url != "" && date != "" {
				title = fmt.Sprintf(`<a href="%s">%s</a>`, html.EscapeString(url), version)
			}
			if date != "" {
				title += fmt.Sprintf(` <time datetime="%s">%s</time>`, date, date)
			}
			fmt.Fprintf(&body, "<h2 id=\"%s\">%s</h2>\n", id, title)
		case strings.HasPrefix(line, "### "):
			fmt.Fprintf(&body, "<h3>%s</h3>\n", inline(strings.TrimPrefix(line, "### ")))
		case unsupported.MatchString(line):
			return "", fmt.Errorf("CHANGELOG.md line %d: unsupported Markdown %q", number+1, line)
		default:
			fmt.Fprintf(&body, "<p>%s</p>\n", inline(line))
		}
	}
	if list {
		body.WriteString("</ul>\n")
	}
	name := strings.ToUpper(brand.Name[:1]) + brand.Name[1:]
	return strings.NewReplacer("{{name}}", name, "{{initial}}", name[:1], "{{repo}}", "https://github.com/argus-foundry/"+brand.Name, "{{body}}", body.String()).Replace(shell), nil
}

const shell = `<!doctype html>
<!-- Generated from CHANGELOG.md by make site-changelog. Do not edit. -->
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Changelog – {{name}}</title>
<meta name="description" content="What changed in each {{name}} release.">
<meta name="color-scheme" content="dark light">
<meta name="theme-color" content="#07070d" media="(prefers-color-scheme: dark)">
<meta name="theme-color" content="#ffffff" media="(prefers-color-scheme: light)">
<link rel="icon" href="site/favicon.svg" type="image/svg+xml">
<link rel="stylesheet" href="site/site.css">
<link rel="stylesheet" href="site/changelog.css">
</head>
<body>
<a class="skip" href="#main">Skip to content</a>

<header class="site-header">
  <div class="wrap">
    <a class="brand" href="./" aria-label="{{name}} home"><span class="mark" aria-hidden="true">{{initial}}</span>{{name}}</a>
    <nav class="site-nav" aria-label="Site">
      <ul>
        <li><a href="./#how">How it works</a></li>
        <li><a href="./#features">Features</a></li>
        <li><a href="./#install">Install</a></li>
        <li><a href="./#docs">Docs</a></li>
        <li><a href="changelog.html" aria-current="page">Changelog</a></li>
        <li><a href="{{repo}}">GitHub</a></li>
      </ul>
    </nav>
  </div>
</header>

<main id="main">
<div class="wrap changelog">
<h1>Changelog</h1>
{{body}}</div>
</main>

<footer class="site-footer">
  <div class="wrap">
    <p><span class="mark small" aria-hidden="true">{{initial}}</span>{{name}}</p>
    <ul>
      <li><a href="{{repo}}">Source on GitHub</a></li>
      <li><a href="./">Home</a></li>
      <li><a href="#main">Back to top</a></li>
    </ul>
  </div>
</footer>
</body>
</html>
`
