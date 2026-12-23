const assert = require("node:assert/strict");
const test = require("node:test");
require("../internal/api/static/markup.js");
require("../internal/api/static/local-paths.js");

class Element {
  constructor(tag) {
    this.tag = tag;
    this.children = [];
    this.attributes = {};
  }
  append(...nodes) { this.children.push(...nodes); }
  set textContent(text) { this.children = [text]; }
  get textContent() { return this.children.map(node => typeof node === "string" ? node : node.textContent).join(""); }
  setAttribute(name, value) { this.attributes[name] = value; }
  addEventListener() {}
  all(tag) {
    return this.children.flatMap(node => {
      if (typeof node === "string") return [];
      return node.tag === tag ? [node, ...node.all(tag)] : node.all(tag);
    });
  }
}

const doc = {
  location: new URL("https://review.example.test/decide"),
  createElement: tag => new Element(tag),
  createTextNode: text => text,
};
const render = text => globalThis.BoardDecisions.markup(text, doc);

test("renders the complete query URL in the nested list item", () => {
  const url = "https://sketch.thanx.com/frames/app-installs-per-location-per-month?tab=review&variant=main&v=1.0b";
  const label = "App installs per location per month";
  const root = render(`- **Nothing to note (7):**\n  - [${label}](${url}), 1.0b`);
  const [nested] = root.all("li")[0].all("li");
  const [link] = nested.all("a");
  assert.equal(root.all("a").length, 1);
  assert.equal(nested.textContent, label + ", 1.0b");
  assert.equal(link.textContent, label);
  assert.deepEqual(link.attributes, {
    href: url, target: "_blank", rel: "noopener noreferrer",
  });
});

test("local paths preserve literal copy controls and gain view links only when configured", () => {
  const source = 'Read "/tmp/file with spaces.md", ~/note.txt and (/tmp/photo.png). Ignore `/tmp/code` and https://example.test/a.';
  const paths = ["/tmp/file with spaces.md", "~/note.txt", "/tmp/photo.png"];
  assert.deepEqual([...globalThis.LocalPaths.scan(source)], paths.map(path => ({
    path, start: source.indexOf(path), end: source.indexOf(path) + path.length,
  })));
  const renderPaths = () => {
    const node = new Element("div");
    globalThis.BoardLocalPaths.append(node, source, doc);
    assert.equal(node.textContent, source);
    assert.deepEqual(node.all("button").map(button => button.attributes["aria-label"]), paths.map(path => "Copy path: " + path));
    return node.all("a");
  };
  assert.equal(renderPaths().length, 0);
  globalThis.LocalPaths.configure({baseURL: "/api/local-files/"});
  try {
    const links = renderPaths();
    assert.deepEqual(links.filter(link => link.textContent).map(link => link.textContent), paths);
    assert.deepEqual(links.filter(link => !link.textContent).map(link => link.attributes["aria-label"]), paths.map(path => "View: " + path));
    globalThis.LocalPaths.configure({baseURL: "//other.example.test/files"});
    assert.equal(renderPaths().length, 0);
  } finally {
    globalThis.LocalPaths.configure({});
  }
});

test("handles balanced parentheses and preserves adjacent bare links and code", () => {
  const url = "https://example.test/a(b(c)d)?x=1&y=2";
  const code = "[literal](https://example.test)";
  const root = render(`**[https://label.test](${url})**, https://bare.test/a(b). \`${code}\``);
  assert.deepEqual(root.all("a").map(node => node.attributes.href), [url, "https://bare.test/a(b)"]);
  assert.equal(root.all("strong")[0].all("a")[0].textContent, "https://label.test");
  assert.equal(root.all("code")[0].textContent, code);
  assert.equal(root.textContent, `https://label.test, https://bare.test/a(b). ${code}`);
});

test("renders HTML characters as literal label and attribute values", () => {
  const url = 'http://example.test/?x="quoted"&y=<tag>';
  const root = render('[<em> & "text"](' + url + ') [Contact](mailto:help@example.test)');
  const [link, mail] = root.all("a");
  assert.equal(link.textContent, '<em> & "text"');
  assert.deepEqual(link.children, ['<em> & "text"']);
  assert.equal(link.attributes.href, url);
  assert.equal(mail.attributes.href, "mailto:help@example.test");
});

test("preserves rejected Markdown links as literal text", () => {
  const input = "[bad](javascript:alert(1)) [data](data:text/plain,https://example.test) [relative](//example.test) [file](file:///tmp/demo)";
  const root = render(input);
  assert.equal(root.textContent, input);
  assert.equal(root.all("a").length, 0);
});

test("renders headings and fenced blocks", () => {
  const source = "# File viewer test\n## Part two ##\n### Three\n###### Six\n#123 is an item\n`# code`\n\n```sh\n# comment\n- not a list\n```\n~~~\n## unclosed";
  const root = render(source);
  assert.deepEqual(["h1", "h2", "h3", "h6"].map(tag => root.all(tag).map(node => node.textContent)),
    [["File viewer test"], ["Part two"], ["Three"], ["Six"]]);
  assert.deepEqual(root.all("p").map(node => node.textContent), ["#123 is an item # code"]);
  assert.deepEqual(root.all("pre").map(node => node.textContent), ["# comment\n- not a list", "## unclosed"]);
  assert.equal(root.all("li").length, 0);
});

test("keeps blank lines at the start of a fenced block", () => {
  const root = render("```\n\n\nfoo\n\n```");
  assert.equal(root.all("pre")[0].textContent, "\n\nfoo\n");
});

const sample = [
  "The pilot is not affected. A read-only check found nobody affected.",
  "| What the user sees | Today | Option 1 (dashboard) | Option 2 (each report) |",
  "|---|---|---|---|",
  '| A headline number | 0 | "This section is not available." | "–", "Hidden for your role" |',
  '| A filter list that reads hidden data | empty list | "couldn\'t load. Retry" | empty list |',
  "Picture with made-up data: /private/tmp/claude-501/s/895028070727/scratchpad/hidden/sample/host-error-sample.png",
].join("\n");
const rows = root => root.all("tr").map(tr => tr.children.filter(node => typeof node !== "string").map(cell => cell.textContent));

test("renders a table that has no blank lines around it", () => {
  const root = new Element("div");
  root.append(globalThis.BoardDecisions.markup(sample, doc, true));
  assert.equal(root.all("table").length, 1);
  assert.equal(root.all("th").length, 4);
  assert.equal(rows(root).length, 3);
  assert.deepEqual(rows(root)[1], ["A headline number", "0", '"This section is not available."', '"–", "Hidden for your role"']);
  const paragraphs = root.all("p").map(p => p.textContent);
  assert.deepEqual(paragraphs, [sample.split("\n")[0], sample.split("\n")[5]]);
  assert(root.all("button").some(b => b.attributes["aria-label"].endsWith("host-error-sample.png")));
});

test("tables handle alignment, outer pipes, escapes, code and uneven rows", () => {
  const root = render("a | **b** | c\n:--|:-:|--:\n`x|y` | p\\|q\n1 | 2 | 3 | 4\n[l](https://example.test/a) | ~~s~~ |\n\nafter");
  assert.deepEqual(rows(root), [["a", "b", "c"], ["x|y", "p|q", ""], ["1", "2", "3 | 4"], ["l", "s", ""]]);
  assert.deepEqual(root.all("th").map(th => th.attributes["data-align"]), ["left", "center", "right"]);
  assert.equal(root.all("code").length, 1);
  assert.equal(root.all("strong").length, 1);
  assert.equal(root.all("del").length, 1);
  assert.equal(root.all("a").length, 1);
  assert.equal(root.all("p")[0].textContent, "after");
});

test("pipes without a matching delimiter row stay text", () => {
  for (const source of ["a | b\nc | d", "| a | b |\n|---|\n| 1 | 2 |", "run `a | b`\n|---|---|", "x || y\n---"]) {
    assert.equal(render(source).all("table").length, 0, source);
  }
});

test("renders the other common blocks", () => {
  const root = render("## Part\n#123 is an item\n```sh\n# comment | **x**\n```\n> quoted\n> - item\n---\n3. three\n- [ ] open\n- [x] done\n* star\n~~gone~~ <b>raw</b> ![i](https://example.test/i.png)");
  assert.equal(root.all("h2")[0].textContent, "Part");
  assert.equal(root.all("pre")[0].textContent, "# comment | **x**");
  assert.equal(root.all("blockquote")[0].all("li")[0].textContent, "item");
  assert.equal(root.all("hr").length, 1);
  assert.equal(root.all("ol")[0].attributes.start, "3");
  assert.deepEqual(root.all("li").slice(2, 4).map(li => li.textContent), ["open", "done"]);
  assert.deepEqual(root.all("span").map(span => span.attributes["aria-label"]), ["Not done", "Done"]);
  assert.equal(root.all("input").length, 0);
  assert.equal(root.all("del")[0].textContent, "gone");
  assert.equal(root.all("b").length + root.all("img").length, 0);
});

test("hostile sizes stay bounded", () => {
  const wide = "a|".repeat(8000) + "\n" + "-|".repeat(8000) + "\n" + "|\n".repeat(8000);
  assert(render(wide).all("td").length <= 1000);
  const started = process.hrtime.bigint();
  render("# a" + " ".repeat(60000) + "x");
  assert(Number(process.hrtime.bigint() - started) < 5e8, "a long heading renders quickly");
});

test("a quote nested past the limit stays text", () => {
  assert.equal(render(">".repeat(5000) + " deep").all("blockquote").length, 8);
});

const paths = root => root.all("a").filter(link => link.textContent).map(link => link.textContent);
const endpointed = run => {
  globalThis.LocalPaths.configure({baseURL: "/api/local-files"});
  try { run(); } finally { globalThis.LocalPaths.configure({}); }
};
const localMarkup = text => globalThis.BoardDecisions.markup(text, doc, true);

test("a code span that is one local path gets the path controls inside it", () => {
  const found = ["/tmp/report.html", "~/.sketch/staging/x/report.html", "/Users/a/.config/app.toml", '"/tmp/file with spaces.md"', "'~/My Notes/a.md'"];
  endpointed(() => {
    for (const content of found) {
      const source = "- **see `" + content + "`** now";
      const root = localMarkup(source);
      const [code] = root.all("code");
      const path = content.replace(/^["']|["']$/g, "");
      assert.equal(code.textContent, content);
      assert.deepEqual(paths(code), [path], content);
      assert.deepEqual(code.all("button").map(button => button.attributes["aria-label"]), ["Copy path: " + path]);
      assert.equal(root.textContent, "see " + content + " now");
    }
    for (const source of ["# `/tmp/a.md`", "> `/tmp/a.md`", "a | b\n--|--\n`/tmp/a.md` | 1"]) {
      assert.deepEqual(paths(localMarkup(source).all("code")[0]), ["/tmp/a.md"], source);
    }
  });
});

test("other code stays literal", () => {
  endpointed(() => {
    for (const content of ["cat /tmp/a", "/tmp/a /tmp/b", "/tmp/file with spaces.md", "/tmp/a.", " /tmp/a", "/tmp/a ", " /tmp/a ", "(/tmp/a)", '"/tmp/a', "https://example.test/a", "file:///tmp/a", "//host/a", "./a", "/", "~/", "plain"]) {
      const [code] = localMarkup("`" + content + "`").all("code");
      assert.deepEqual(code.children, [content], content);
    }
    const fenced = localMarkup("```\n/tmp/a\n```\n~~~\n`/tmp/b`\n~~~");
    assert.equal(fenced.all("a").length + fenced.all("button").length, 0);
    assert.deepEqual(render("`/tmp/a`").all("code")[0].children, ["/tmp/a"], "local paths not requested");
  });
  assert.deepEqual(localMarkup("`/tmp/a`").all("code")[0].children, ["/tmp/a"], "no endpoint");
});

test("trims punctuation and unbalanced brackets from bare links", () => {
  for (const [text, url] of [
    ["https://e.test/a(b)", "https://e.test/a(b)"],
    ["(https://e.test/a(b)).", "https://e.test/a(b)"],
    ["https://e.test/a(b(c)d)))", "https://e.test/a(b(c)d)"],
    ["https://e.test/a[1]{2}]}!?", "https://e.test/a[1]{2}"],
    ["https://e.test/a).)],:;", "https://e.test/a"],
    ["https://e.test/)a(", "https://e.test/)a("],
    ["https://e.test/((a)", "https://e.test/((a)"],
  ]) {
    const root = render(text);
    assert.deepEqual(root.all("a").map(link => link.textContent), [url], text);
    assert.equal(root.textContent, text);
  }
});

// Linear trimming takes milliseconds here and quadratic trimming takes minutes,
// so the limit separates them on any machine.
test("a very long run of closing brackets renders quickly", () => {
  const url = "https://e.test/a(b)";
  const source = [")", "]", "}"].map(close => url + close.repeat(200000)).join(" ");
  try {
    // Item bodies render with local paths on; other fields render without.
    for (const localPaths of [false, true]) {
      globalThis.renderHostile = () => globalThis.BoardDecisions.markup(source, doc, localPaths);
      const root = require("node:vm").runInThisContext("renderHostile()", {timeout: 10000});
      assert.deepEqual(root.all("a").map(link => link.textContent), [url, url, url]);
      assert.equal(root.textContent, source);
    }
  } finally {
    delete globalThis.renderHostile;
  }
});
