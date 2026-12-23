// Prints the text Decide renders for each source read as JSON from stdin.
const fs = require("node:fs");
require("../internal/api/static/markup.js");

const text = node => typeof node === "string" ? node : node.children.map(text).join("");
const element = () => ({
  children: [],
  append(...nodes) { this.children.push(...nodes); },
  set textContent(value) { this.children = [value]; },
  get textContent() { return text(this); },
  setAttribute() {},
});
const doc = {createElement: element, createTextNode: value => value};
const {markup, inline} = globalThis.BoardDecisions;

process.stdout.write(JSON.stringify(JSON.parse(fs.readFileSync(0, "utf8")).map(source => {
  const field = element();
  inline(field, source, doc);
  return {body: markup(source, doc).textContent, field: field.textContent};
})));
