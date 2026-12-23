const assert = require("node:assert/strict");
const fs = require("node:fs");
const nodePath = require("node:path");
const { chromium, webkit } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));

async function host(page, requests) {
  page.on("request", request => requests.push(request.url()));
  await page.route("**/api/local-files/**", route => {
    const url = new URL(route.request().url()), path = url.searchParams.get("path");
    const file = {path, name: path.split("/").at(-1), allowed: true, size: 512, kind: "markdown", media_type: "text/markdown"};
    if (url.pathname.endsWith("/meta")) return route.fulfill({json: file});
    return route.fulfill({contentType: file.media_type, body: fixture.markdown});
  });
}

// Screenshots of the whole element, however tall, in a light and a dark theme.
async function shoot(page, locator, name) {
  if (!fixture.screenshots) return;
  fs.mkdirSync(fixture.screenshots, {recursive: true});
  const viewport = page.viewportSize();
  const theme = await page.evaluate(() => document.documentElement.dataset.theme);
  const height = await locator.evaluate(node => node.scrollHeight);
  await page.setViewportSize({width: viewport.width, height: Math.ceil(height) + 320});
  for (const [mode, value] of [["light", "sparse"], ["dark", "prism"]]) {
    await page.evaluate(value => { document.documentElement.dataset.theme = value; }, value);
    await locator.screenshot({path: nodePath.join(fixture.screenshots, `${name}-${fixture.browser}-${mode}.png`), animations: "disabled"});
  }
  await page.evaluate(value => { document.documentElement.dataset.theme = value; }, theme);
  await page.setViewportSize(viewport);
}

async function checkRendering(scope) {
  const counts = {h1: 1, h3: 1, em: 7, strong: 4, del: 3, kbd: 2, sub: 1, br: 1, ".md-alert": 5, ".md-table th": 4,
    ".md-checkbox.checked": 1, ".md-footnotes li": 1, ".md-fnref": 1, "blockquote blockquote": 1, "li > p": 2, "li pre": 1,
    "li ul li ol": 1, "details > summary": 1, "img": 0, "b": 0, "button.md-image": 1, "a.md-image": 1};
  for (const [selector, count] of Object.entries(counts)) {
    const found = await scope.locator(selector).count();
    // Lower bounds for the inline elements, which appear in many places.
    if (["em", "strong", "del"].includes(selector)) assert(found >= count, `${selector}: ${found}`);
    else assert.equal(found, count, selector);
  }
  const text = await scope.locator(".md").first().evaluate(node => node.textContent);
  for (const literal of ["snake_case_name", "__init__.py", "*.go", "src/**/*.ts", "2*3*4", "https://example.test/_a_/*b*",
    "*escaped*", "<img src=x onerror=alert(1)> <b>not bold</b>", "indented code *stays* literal"]) {
    assert(text.includes(literal), literal);
  }
}

async function annotate(page, card, from, to, action) {
  await card.locator('[data-field="body"]').evaluate((field, [from, to]) => {
    const find = text => {
      const walker = document.createTreeWalker(field, NodeFilter.SHOW_TEXT);
      for (let node; (node = walker.nextNode());) if (node.textContent.includes(text)) return [node, node.textContent.indexOf(text)];
      throw new Error("missing " + text);
    };
    const range = document.createRange();
    range.setStart(...find(from));
    const [node, at] = find(to);
    range.setEnd(node, at + to.length);
    getSelection().removeAllRanges();
    getSelection().addRange(range);
    field.dispatchEvent(new MouseEvent("mouseup", {bubbles: true}));
  }, [from, to]);
  await page.locator("#selection-toolbar").getByRole("button", {name: action, exact: true}).click();
}

async function check(page, launch, mobile) {
  const requests = [], errors = [];
  await host(page, requests);
  page.on("pageerror", error => errors.push(error.message));
  await page.goto(launch);
  const card = page.locator("section.decision").filter({hasText: "Does all of this render"}).first();
  await card.locator(".md-footnotes").waitFor();
  await checkRendering(card);
  for (const selector of ["html", "#board-scroll"]) {
    assert.equal(await page.locator(selector).evaluate(node => (node.scrollLeft = 1000, node.scrollLeft)), 0, selector);
  }
  assert(await card.evaluate(node => node.scrollWidth <= node.clientWidth + 1), "the card does not overflow");
  const device = mobile ? "phone" : "desktop";

  // Details start closed, open from the summary and choose nothing.
  const details = card.locator("details");
  assert.equal(await details.evaluate(node => node.open), false);
  await details.locator("summary")[mobile ? "tap" : "click"]();
  assert.equal(await details.evaluate(node => node.open), true);
  assert.equal(await card.locator("input:checked").count(), 0);
  await shoot(page, card, "markdown-card-" + device);

  await card.getByRole("button", {name: "Image: local shot"})[mobile ? "tap" : "click"]();
  const dialog = page.getByRole("dialog");
  await dialog.locator(".md-footnotes").waitFor();
  await checkRendering(dialog);
  assert.equal(await dialog.locator("pre").first().textContent(), "title: Sample");
  assert(await dialog.locator(".local-file-body").evaluate(node => node.scrollWidth <= node.clientWidth + 1));
  await dialog.getByRole("button", {name: "Close", exact: true}).click();

  if (!mobile) {
    await annotate(page, card, "also italic", "Bold too", "Delete");
    await card.locator("mark.range-delete").first().waitFor();
    // Building the card again keeps the details block open.
    assert.equal(await details.evaluate(node => node.open), true);
    await annotate(page, card, "belongs to step one", "nested bullet", "Delete");
    await annotate(page, card, "with a footnote", "The footnote", "Delete");
    await annotate(page, card, "A tip", "Something important", "Delete");
    await annotate(page, card, "More ", "hidden item", "Delete");
    assert.equal(await card.locator(":is(ul, ol, table, tr, details, section, .md, blockquote) > mark").filter({hasText: /^\n$/}).count(), 0);
    await shoot(page, card, "markdown-annotated-desktop");
    const submission = page.waitForResponse(response => response.url().endsWith("/responses"));
    await page.getByRole("button", {name: "Submit", exact: true}).click();
    const body = await (await submission).json();
    assert.equal(body.results[0].outcome, "commented", JSON.stringify(body.results[0]));
    assert.equal(body.results[0].receipt.annotations.length, 5);
  }
  assert.deepEqual(requests.filter(url => url.includes("images.example.test")), [], "no remote image is loaded");
  assert.deepEqual(errors, []);
}

async function main() {
  const browser = fixture.browser === "webkit"
    ? await webkit.launch()
    : await chromium.launch({executablePath: fixture.executablePath || undefined});
  try {
    const desktop = await browser.newPage({viewport: {width: 1200, height: 800}});
    desktop.setDefaultTimeout(5000);
    await check(desktop, fixture.desktop, false);
    const mobile = await browser.newPage({viewport: {width: 390, height: 750}, isMobile: true, hasTouch: true});
    mobile.setDefaultTimeout(5000);
    await check(mobile, fixture.mobile, true);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
