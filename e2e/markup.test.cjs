const assert = require("node:assert/strict");
const test = require("node:test");
require("../internal/api/static/markup.js");

class Element {
  constructor(tag) {
    this.tag = tag;
    this.children = [];
    this.attributes = {};
  }
  append(node) { this.children.push(node); }
  set textContent(text) { this.children = [text]; }
  get textContent() { return this.children.map(node => typeof node === "string" ? node : node.textContent).join(""); }
  setAttribute(name, value) { this.attributes[name] = value; }
  all(tag) {
    return this.children.flatMap(node => {
      if (typeof node === "string") return [];
      return node.tag === tag ? [node, ...node.all(tag)] : node.all(tag);
    });
  }
}

const doc = {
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
