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

const nodes = (root, out = []) => {
  for (const node of root.children) if (typeof node !== "string") { out.push(node.tag); nodes(node, out); }
  return out;
};
const formatted = source => nodes(render(source)).filter(tag => ["em", "strong", "del", "kbd", "sub", "sup"].includes(tag));

test("bold and strikethrough as before, with one narrow italic form", () => {
  for (const [source, tags, text] of [
    ["*a* _b c_", ["em", "em"], "a b c"],
    ["**a** __two words__", ["strong"], "a __two words__"],
    ["***both***", ["strong"], "*both*"],
    ["**a _b_ c**", ["strong", "em"], "a b c"],
    ["~once~ ~~twice~~", ["del", "del"], "once twice"],
    ["*a **b** c*", ["strong"], "*a b c*"],
    ["(*this*).", ["em"], "(this)."],
    ["**bold**ness", ["strong"], "boldness"],
    ["**wraps\nover lines**", [], "**wraps over lines**"],
  ]) {
    assert.deepEqual(formatted(source), tags, source);
    assert.equal(render(source).textContent, text, source);
  }
  assert.equal(render("``a ` b`` `` `c` ``").all("code").map(code => code.textContent).join("|"), "a ` b|`c`");
});

test("addresses keep their characters inside and beside emphasis", () => {
  const url = "https://e.test/_a_/*b*?q=__c__&d=~e~";
  const plain = url.replace(/[_*~]/g, "");
  const root = render(url + " and **see " + plain + "** _" + plain + "_");
  assert.deepEqual(root.all("a").map(a => a.attributes.href), [url, plain, plain]);
  assert.deepEqual(formatted(url + " and **see " + plain + "** _" + plain + "_"), ["strong", "em"]);
  assert.deepEqual(formatted(url), []);
  assert.equal(render("**bold** then " + url).all("a")[0].attributes.href, url);
});

// Recorded from 1.13.1 and from this renderer; internal/board/markdown_test.go
// holds the server to the same text.
const corpus = require("./testdata/emphasis-corpus.json");
const marks = (root, out = []) => {
  for (const node of root.children) if (typeof node !== "string") {
    if (["em", "strong", "del"].includes(node.tag)) out.push([node.tag, node.textContent]);
    marks(node, out);
  }
  return out;
};
const unmarked = text => text.replace(/[*_~]/g, "");

test("the corpus renders as recorded", () => {
  for (const { source, now } of corpus) {
    const root = render(source);
    assert.equal(root.textContent, now.text, source);
    assert.deepEqual(marks(root), now.marks, source);
  }
});

test("bold and strikethrough have not moved since 1.13.1", () => {
  for (const { source, released, now } of corpus) {
    const of = (list, tag) => list.filter(mark => mark[0] === tag).map(mark => unmarked(mark[1]));
    assert.deepEqual(of(now.marks, "strong"), of(released.marks, "strong"), source);
    for (const text of of(released.marks, "del")) assert.ok(of(now.marks, "del").includes(text), source);
    // Only italics and a single tilde are new, and each removes its own markers.
    assert.equal(unmarked(now.text), unmarked(released.text), source);
    if (!now.marks.some(([tag]) => tag !== "strong")) assert.equal(now.text, released.text, source);
  }
});

// EMPHASIS_FUZZ_SECONDS=60 for a long run.
test("generated text loses only the markers of a matched form", () => {
  const atoms = ["a", "b", "Z", "1", " ", " ", " ", "*", "*", "**", "_", "__", "~", "~~", "(", ")", "[", "]", ".", ",", ":", "'", '"', "/", "-", "=", "é", "✅", "\n"];
  const markers = { em: ["*", "_"], strong: ["**"], del: ["~~", "~"] };
  let seed = Number(process.env.EMPHASIS_FUZZ_SEED || 1);
  const random = n => (seed = (seed * 48271) % 2147483647) % n;
  // Puts the markers back around each element and expects the source.
  const restore = (node, source, at) => {
    for (const child of node.children) {
      if (typeof child === "string") {
        // A line end kept in literal text shows as a space.
        assert.equal(source.startsWith(child.replace(/\n/g, " "), at), true, JSON.stringify([source, at, child]));
        at += child.length;
        continue;
      }
      if (!markers[child.tag]) { at = restore(child, source, at); continue; }
      const marker = markers[child.tag].find(m => source.startsWith(m, at));
      assert.ok(marker, JSON.stringify(source));
      at = restore(child, source, at + marker.length);
      assert.equal(source.startsWith(marker, at), true, JSON.stringify(source));
      at += marker.length;
    }
    return at;
  };
  const until = Date.now() + 1000 * Number(process.env.EMPHASIS_FUZZ_SECONDS || 2);
  let count = 0;
  while (Date.now() < until) {
    for (let batch = 0; batch < 500; batch++, count++) {
      let source = "x";
      for (let n = random(24); n; n--) source += atoms[random(atoms.length)];
      source = source.trimEnd() + "y";
      // One paragraph: a line may not start a block.
      source = source.replace(/\n\s*/g, "\nx ").replace(/ +\n/g, "\n");
      const paragraph = render(source).all("p")[0];
      assert.ok(paragraph, JSON.stringify(source));
      const joined = source.replace(/\n/g, " ");
      assert.equal(restore(paragraph, joined, 0), joined.length, JSON.stringify(source));
    }
  }
  assert.ok(count > 0);
});

test("a fence opened on a list marker line does not hide later details", () => {
  for (const source of ["- ```sh\n  ls\n  ```\n\n<details>\nx\n</details>", "- ```\n  never closed\n<details>\nx\n</details>",
    "1. - ~~~\n     </details>\n     ~~~\n\n<details>\nx\n</details>"]) {
    assert.equal(render(source).all("details").length, 1, source);
  }
});

test("escapes, entities and hard breaks", () => {
  const root = render("\\*not\\* \\_it\\_ \\` \\[x](y) &amp; &lt;b&gt; &#65;&#x1F600; &nope; C:\\dir");
  assert.equal(root.textContent, "*not* _it_ ` [x](y) & <b> A\u{1F600} &nope; C:\\dir");
  assert.equal(root.all("b").length + root.all("em").length + root.all("a").length, 0);
  const broken = render("a  \nb\\\nc<br>d\ne");
  assert.equal(broken.all("br").length, 3);
  assert.equal(broken.textContent, "a\nb\nc\nd e");
});

test("only five tags render, and never with attributes", () => {
  const root = render("<kbd>Ctrl</kbd> H<sub>2</sub>O x<sup>2</sup> <KBD>K</KBD>");
  assert.deepEqual(nodes(root).filter(tag => tag !== "p"), ["kbd", "sub", "sup", "kbd"]);
  const literal = '<kbd onclick=x>a</kbd> <img src=x onerror=y> <script>z</script> <b>b</b> <kbd>open <br class=x>\n\n<details open>\n<summary>s</summary>\n</details>';
  const plain = render(literal);
  assert.deepEqual([...new Set(nodes(plain))], ["p"]);
  const folded = render("<details>\n<summary>Why *so*</summary>\n\n- x\n\n</details>\nafter");
  const [details] = folded.all("details");
  assert.deepEqual(details.attributes, {});
  assert.equal(details.all("summary")[0].textContent, "Why so");
  assert.equal(details.all("li")[0].textContent, "x");
  assert.equal(folded.all("p")[0].textContent, "after");
  assert.equal(render("<details><summary>one line</summary>\nbody\n</details>").all("summary")[0].textContent, "one line");
});

test("reference links, autolinks and definitions", () => {
  const root = render('[t][R] [r][] [r] [no] <https://a.test/x> <a@b.co> www.example.com c@d.org <javascript:x>\n[r]: https://x.test/r "Title"\n[unused]: https://x.test/u\n[error]: timeout\n[bad]: javascript:x\n[b][bad]');
  assert.deepEqual(root.all("a").map(a => a.attributes.href), [
    "https://x.test/r", "https://x.test/r", "https://x.test/r", "https://a.test/x", "mailto:a@b.co",
    "http://www.example.com", "mailto:c@d.org", "https://x.test/u",
  ]);
  assert.equal(root.all("a")[0].attributes.title, "Title");
  const text = root.textContent;
  for (const kept of ["[no]", "<javascript:x>", "[unused]: ", "[error]: timeout", "[bad]: javascript:x", "[b][bad]"]) assert(text.includes(kept), kept);
  assert(!text.includes("[r]: "), "a used definition is hidden");
  assert.equal(render('[t](https://x.test/a "Title")').all("a")[0].attributes.title, "Title");
});

test("images never load and link instead", () => {
  const root = render("![chart](https://x.test/c.png) ![](https://x.test/d.png) ![shot](/tmp/s.png) ![rel](a.png) ![d](data:image/png;base64,x) [![badge](https://x.test/b.png)](https://x.test/ci)");
  assert.equal(root.all("img").length, 0);
  assert.deepEqual(root.all("a").map(a => [a.textContent, a.attributes.href]), [
    ["chart", "https://x.test/c.png"], ["https://x.test/d.png", "https://x.test/d.png"], ["badge", "https://x.test/ci"], ["badge", "https://x.test/b.png"],
  ]);
  assert.equal(root.all("a")[0].attributes["aria-label"], "Image: chart");
  assert(root.textContent.includes("shot ![rel](a.png) ![d](data:image/png;base64,x)"));
  endpointed(() => {
    const local = localMarkup("![shot](/tmp/s.png)");
    assert.deepEqual(local.all("button").map(b => b.attributes["aria-label"]), ["Image: shot", "Copy path: /tmp/s.png"]);
    assert.equal(local.textContent, "shot");
  });
});

test("a definition's address is not repeated into the text", () => {
  const root = render("![][r] ![][r]\n[r]: https://x.test/" + "a".repeat(5000));
  assert.equal(root.textContent, "image image");
  assert.equal(root.all("a").length, 2);
});

test("setext headings, indented code and nested blocks", () => {
  const root = render("One\n===\nTwo\nlines\n---\n\n    code\n      *more*\n\ntext\n    continued\n\n> a\n> > b\n> - c\n\n~~~\n`x`\n~~~");
  assert.deepEqual([root.all("h1")[0].textContent, root.all("h2")[0].textContent], ["One", "Two lines"]);
  assert.deepEqual(root.all("pre").map(pre => pre.textContent), ["code\n  *more*", "`x`"]);
  assert(root.all("p").some(p => p.textContent === "text continued"));
  assert.equal(root.all("blockquote").length, 2);
  assert.equal(root.all("blockquote")[0].all("li")[0].textContent, "c");
});

test("list items hold paragraphs, code and mixed nested lists", () => {
  const root = render("- a\n\n  second\n\n  ```\n  f\n  ```\n  1) n\n  2) m\n     - deep\n- b\n\n- c\nafter");
  const [list] = root.all("ul");
  const items = list.children.filter(node => node.tag === "li");
  assert.equal(items.length, 3);
  assert.deepEqual(items[0].all("p").map(p => p.textContent), ["a", "second"]);
  assert.equal(items[0].all("pre")[0].textContent, "f");
  assert.equal(items[0].all("ol")[0].all("ul")[0].textContent, "deep");
  assert.equal(items[1].all("p").length, 0, "a single paragraph stays inline");
  assert.equal(root.all("p").at(-1).textContent, "after");
});

test("footnotes and alerts", () => {
  const root = render("x[^b] y[^a] z[^missing] `[^a]`\n[^a]: note *a*\n[^b]: one\n    more\n[^c]: unused");
  assert.deepEqual(root.all("sup").map(sup => sup.textContent), ["1", "2"]);
  const [notes] = root.all("section");
  assert.deepEqual(notes.all("li").map(li => [li.attributes.value, li.textContent]), [["1", "one more"], ["2", "note a"], ["3", "unused"]]);
  assert(root.textContent.includes("z[^missing] [^a]"));
  for (const kind of ["NOTE", "tip", "Important", "WARNING", "CAUTION"]) {
    const alert = render(`> [!${kind}]\n> careful *now*`);
    const [box] = alert.all("div").filter(div => div.className?.startsWith("md-alert"));
    assert.equal(box.attributes.role, "note");
    assert.equal(box.attributes["aria-label"].toUpperCase(), kind.toUpperCase());
    assert.equal(alert.textContent, "careful now");
  }
  assert.equal(render("> [!OTHER]\n> x").all("blockquote")[0].textContent, "[!OTHER] x");
});

test("front matter in a file preview is not a heading", () => {
  const root = globalThis.BoardDecisions.markup("---\ntitle: x\n---\n# Doc", doc, false, {frontMatter: true});
  assert.equal(root.all("pre")[0].textContent, "title: x");
  assert.equal(root.all("h2").length, 0);
  assert.equal(root.all("h1")[0].textContent, "Doc");
});

// Each of these takes milliseconds when rendering is linear and minutes when it
// is quadratic.
test("long runs of markers and deep nesting render quickly", () => {
  const size = 100000;
  const run = unit => unit.repeat(Math.ceil(size / unit.length)).slice(0, size);
  const nest = (open, close) => open.repeat(size / (open.length + close.length)) + close.repeat(size / (open.length + close.length));
  const sources = [
    ...["*", "_", "~", "[", "]", ">", "`", "<", "&", "![", "*a ", "a_ ", "*a_ ", "a* _b ", "*a **b ", "__a", "[a](", "<kbd>", "- ", "> ",
      "<details>\n", "[^1]: a\n", "a\n===\n", "a\n", "a.", "a@", "*_a", "https://", "/a_ ", "\"/ ", "\\", "a|"].map(run),
    run("*a ") + run("a* "), nest("[", "]"), nest("[a](", ")"), nest("<kbd>", "</kbd>"), nest("<details>\n", "</details>\n"),
    "[r]: https://x.test\n" + nest("[", "]"), "[^a]: x\n" + run("[^a]"), "x@" + run("a."),
    Array.from({length: 450}, (_, n) => "`".repeat(n + 1)).join("a"),
    Array.from({length: 600}, (_, n) => " ".repeat(n) + "- a").join("\n"),
    "- a\n" + "\n".repeat(size) + "b", run("a|") + "\n" + run("-|"),
  ];
  try {
    for (const source of sources) {
      globalThis.renderHostile = () => globalThis.BoardDecisions.markup(source, doc, true);
      require("node:vm").runInThisContext("renderHostile()", {timeout: 5000});
    }
  } finally {
    delete globalThis.renderHostile;
  }
});
