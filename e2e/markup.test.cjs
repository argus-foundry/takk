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

test("renders headings and fenced blocks only when blocks are enabled", () => {
  const source = "# File viewer test\n## Part two ##\n### Three\n###### Six\n#123 is an item\n`# code`\n\n```sh\n# comment\n- not a list\n```\n~~~\n## unclosed";
  const root = globalThis.BoardDecisions.markup(source, doc, false, {blocks: true});
  assert.deepEqual(["h1", "h2", "h3", "h6"].map(tag => root.all(tag).map(node => node.textContent)),
    [["File viewer test"], ["Part two"], ["Three"], ["Six"]]);
  assert.deepEqual(root.all("p").map(node => node.textContent), ["#123 is an item # code"]);
  assert.deepEqual(root.all("pre").map(node => node.textContent), ["# comment\n- not a list", "## unclosed"]);
  assert.equal(root.all("li").length, 0);
  // Board item text keeps its literal rendering, which annotation anchors hash.
  assert.equal(render("# Title").textContent, "# Title");
  assert.equal(render("# Title").all("h1").length, 0);
});

test("keeps blank lines at the start of a fenced block", () => {
  const root = globalThis.BoardDecisions.markup("```\n\n\nfoo\n\n```", doc, false, {blocks: true});
  assert.equal(root.all("pre")[0].textContent, "\n\nfoo\n");
});
