const assert = require("node:assert/strict");
const fs = require("node:fs");
const nodePath = require("node:path");
const zlib = require("node:zlib");
const { chromium, webkit } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const sizes = {tall: [280, 1600], wide: [1600, 500], small: [60, 240], strip: [80, 20], square: [300, 300]};
// A real PNG with eight coloured bands, so screenshots show which part is in view.
function png([width, height]) {
  const colors = [[228, 120, 120], [228, 180, 90], [210, 210, 90], [120, 200, 120], [100, 200, 200], [120, 150, 230], [180, 130, 220], [220, 130, 180]];
  const rows = Buffer.alloc(height * (width * 3 + 1));
  for (let y = 0, at = 0; y < height; y++) {
    rows[at++] = 0;
    for (let x = 0; x < width; x++, at += 3) {
      const edge = x < 4 || x >= width - 4 || y < 4 || y >= height - 4;
      rows.set(edge ? [20, 20, 20] : colors[Math.floor(y * 8 / height)], at);
    }
  }
  const crc = data => {
    let value = ~0;
    for (const byte of data) {
      value ^= byte;
      for (let n = 0; n < 8; n++) value = value >>> 1 ^ (0xedb88320 & -(value & 1));
    }
    return ~value >>> 0;
  };
  const chunk = (type, data) => {
    const body = Buffer.concat([Buffer.from(type), data]), out = Buffer.alloc(body.length + 8);
    out.writeUInt32BE(data.length, 0);
    body.copy(out, 4);
    out.writeUInt32BE(crc(body), body.length + 4);
    return out;
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0);
  header.writeUInt32BE(height, 4);
  header.set([8, 2, 0, 0, 0], 8);
  return Buffer.concat([Buffer.from("\x89PNG\r\n\x1a\n", "latin1"), chunk("IHDR", header),
    chunk("IDAT", zlib.deflateSync(rows)), chunk("IEND", Buffer.alloc(0))]);
}

async function host(page) {
  await page.route("**/api/local-files/**", route => {
    const url = new URL(route.request().url()), path = url.searchParams.get("path");
    const name = path.split("/").at(-1), image = sizes[name.replace(".png", "")];
    const file = {path, name, allowed: true, size: 512, kind: image ? "image" : "markdown",
      media_type: image ? "image/png" : "text/markdown"};
    if (url.pathname.endsWith("/meta")) return route.fulfill({json: file});
    return route.fulfill({contentType: file.media_type, body: image ? png(image) : fixture.markdown});
  });
}

async function shoot(page, name) {
  if (!fixture.screenshots) return;
  fs.mkdirSync(fixture.screenshots, {recursive: true});
  const theme = await page.evaluate(() => document.documentElement.dataset.theme);
  for (const [mode, value] of [["light", "sparse"], ["dark", "prism"]]) {
    await page.evaluate(value => { document.documentElement.dataset.theme = value; }, value);
    await page.screenshot({path: nodePath.join(fixture.screenshots, `${name}-${fixture.browser}-${mode}.png`), animations: "disabled"});
  }
  await page.evaluate(value => { document.documentElement.dataset.theme = value; }, theme);
}

const noSidewaysScroll = locator => locator.evaluate(node => node.scrollWidth <= node.clientWidth + 1);

async function checkTable(page, scope, mobile) {
  const table = scope.locator(".md-table").first();
  await table.waitFor();
  assert.equal(await table.locator("th").count(), 4);
  assert.equal(await table.locator("tbody tr").count(), 2);
  assert.equal(await scope.locator(".md-table").count(), 1);
  const narrowest = await table.locator("th, td").evaluateAll(cells => Math.min(...cells.map(cell => cell.getBoundingClientRect().width)));
  assert(narrowest >= 70, "columns stay readable: " + narrowest);
  if (mobile) {
    assert(await table.evaluate(node => node.scrollWidth > node.clientWidth + 20), "the table scrolls in its own container");
    assert(await table.evaluate(node => (node.scrollLeft = 1000, node.scrollLeft > 0)));
    await table.evaluate(node => { node.scrollLeft = 0; });
  }
  for (const tag of ["blockquote", "hr", "pre", ".md-checkbox.checked", "ol[start='3']"]) {
    assert(await scope.locator(tag).count() >= 1, tag);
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
  await page.locator("#selection-toolbar").getByRole("button", {name: action, exact: true}).click().catch(async error => {
    console.error(await page.evaluate(() => ({selected: String(getSelection()), toolbar: document.getElementById("selection-toolbar").outerHTML,
      active: document.activeElement?.outerHTML.slice(0, 200), dialogs: document.querySelectorAll("dialog[open]").length,
      status: document.getElementById("status")?.textContent})));
    throw error;
  });
}

async function checkAnnotations(page) {
  const card = page.locator("section.decision").filter({hasText: "Which layout"}).first();
  const layout = () => card.locator("th, td").evaluateAll(cells => cells.map(cell => {
    const {width, height} = cell.getBoundingClientRect();
    return [Math.round(width), Math.round(height)];
  }));
  // Desktop opens a side panel with the first annotation, which narrows the card.
  await annotate(page, card, "nobody affected", "What the user", "Delete");
  await card.locator("mark.range-delete").first().waitFor();
  const before = await layout();
  await annotate(page, card, "headline number", "empty list", "Delete");
  await annotate(page, card, "couldn't load", "Retry", "Delete");
  await card.locator("td mark").filter({hasText: "headline number"}).waitFor();
  assert.deepEqual(await layout(), before, "highlights leave the table layout alone");
  assert.equal(await card.locator(":is(table, thead, tbody, tr, ul, ol) > mark").count(), 0);
  await shoot(page, "table-annotated-desktop");
  const submission = page.waitForResponse(response => response.url().endsWith("/responses"));
  await page.getByRole("button", {name: "Submit", exact: true}).click();
  const body = await (await submission).json();
  assert.equal(body.results[0].outcome, "commented", JSON.stringify(body.results[0]));
  assert.equal(body.results[0].receipt.annotations.length, 3);
  assert.match(body.results[0].receipt.annotations[1].quote, /^headline number\t0\t/);
}

async function checkZoom(page, mobile) {
  const device = mobile ? "phone" : "desktop";
  const dialog = page.getByRole("dialog");
  const image = dialog.getByRole("img");
  const pane = dialog.locator(".local-file-image-pane");
  const zoomIn = dialog.getByRole("button", {name: "Zoom in"});
  const zoomOut = dialog.getByRole("button", {name: "Zoom out"});
  const press = locator => locator[mobile ? "tap" : "click"]();
  const close = () => press(dialog.getByRole("button", {name: "Close", exact: true}));
  const open = async name => {
    await press(page.getByRole("link", {name: `/tmp/${name}.png`, exact: true}));
    await page.waitForFunction(() => document.querySelector("dialog[open] img")?.naturalWidth > 0);
    await page.waitForTimeout(100);
  };
  const fullWidth = async () => {
    await zoomOut.waitFor();
    const box = await pane.evaluate(node => {
      const image = node.querySelector("img").getBoundingClientRect(), pane = node.getBoundingClientRect();
      const body = node.parentElement, style = getComputedStyle(body);
      return {image: image.width, height: image.height, gap: image.left - pane.left, client: node.clientWidth,
        content: body.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight), pane: pane.width,
        natural: node.querySelector("img").naturalHeight / node.querySelector("img").naturalWidth};
    });
    assert(Math.abs(box.image - box.client) <= 1 && Math.abs(box.pane - box.content) <= 1, "full width: " + JSON.stringify(box));
    assert(Math.abs(box.gap) <= 1, "no gutter");
    assert(Math.abs(box.height - box.image * box.natural) <= 2, "aspect ratio " + JSON.stringify(box));
    for (const node of [pane, dialog.locator(".local-file-body"), dialog]) assert(await noSidewaysScroll(node), "no sideways scroll");
  };
  const fitted = async () => {
    await zoomIn.waitFor();
    assert(await pane.evaluate(node => {
      const image = node.querySelector("img").getBoundingClientRect(), box = node.getBoundingClientRect();
      return image.height <= box.height + 1 && image.width <= box.width + 1 && node.scrollTop === 0;
    }), "whole image fit");
  };

  for (const name of ["tall", "small"]) {
    await open(name);
    await fitted();
    await shoot(page, `viewer-bar-${name}-${device}`);
    await press(zoomIn);
    await fullWidth();
    assert.equal(await pane.evaluate(node => node.scrollTop), 0, "starts at the top");
    await shoot(page, `zoomed-${name}-${device}`);
    assert(await pane.evaluate(node => (node.scrollTop = 200, node.scrollTop > 0)), "scrolls vertically");
    await press(zoomOut);
    await fitted();
    // Zooming on a point keeps it where it was pressed.
    const box = await image.boundingBox();
    const point = {x: box.width / 2, y: box.height * .75};
    await image[mobile ? "tap" : "click"]({position: point});
    await fullWidth();
    const kept = await image.evaluate((node, y) => {
      const pane = node.parentElement.getBoundingClientRect();
      return (pane.top + y - node.getBoundingClientRect().top) / node.getBoundingClientRect().height;
    }, point.y);
    const content = Math.min(box.width / sizes[name][0], box.height / sizes[name][1]) * sizes[name][1];
    const pressed = (point.y - (box.height - content) / 2) / content;
    assert(Math.abs(kept - pressed) < .03, `point kept: ${kept} != ${pressed}`);
    await press(image);
    await fitted();
    // The control works from the keyboard.
    await zoomIn.focus();
    await page.keyboard.press("Enter");
    await fullWidth();
    await page.keyboard.press("Enter");
    await fitted();
    await close();
  }

  for (const name of ["wide", "strip"]) {
    await open(name);
    assert.equal(await zoomIn.count(), 0, name + " already fills the width");
    await press(image);
    assert.equal(await pane.evaluate(node => node.classList.contains("zoomed")), false);
    await shoot(page, `viewer-${name}-${device}`);
    await close();
  }

  const viewport = page.viewportSize();
  await page.setViewportSize(mobile ? {width: 750, height: 390} : {width: 700, height: 900});
  await open("square");
  if (mobile) {
    await press(zoomIn);
    await fullWidth();
  } else {
    assert.equal(await zoomIn.count(), 0);
  }
  // Rotating or resizing recomputes both the width and whether zoom applies.
  await page.setViewportSize(viewport);
  if (mobile) {
    await page.waitForFunction(() => !document.querySelector(".local-file-image-pane.zoomed"));
    assert.equal(await zoomIn.count(), 0);
  } else {
    await press(zoomIn);
    await fullWidth();
    await page.setViewportSize({width: 1000, height: 700});
    await fullWidth();
    await page.setViewportSize(viewport);
  }
  await close();
}

async function check(page, launch, mobile) {
  await host(page);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  await page.goto(launch);
  const card = page.locator("section.decision").filter({hasText: "Which layout"}).first();
  await checkTable(page, card, mobile);
  assert(await card.getByRole("button", {name: /^Copy path: .*host-error-sample\.png$/}).isVisible());
  assert(await card.getByRole("link", {name: /^View: .*host-error-sample\.png$/}).isVisible());
  // Neither the page nor the board column can be moved sideways.
  for (const selector of ["html", "#board-scroll"]) {
    assert.equal(await page.locator(selector).evaluate(node => (node.scrollLeft = 1000, node.scrollLeft)), 0, selector);
  }
  const device = mobile ? "phone" : "desktop";
  await card.locator(".md-table").scrollIntoViewIfNeeded();
  await shoot(page, "table-body-" + device);

  await page.getByRole("link", {name: "View: /tmp/report.md", exact: true}).click();
  const dialog = page.getByRole("dialog");
  await checkTable(page, dialog, mobile);
  for (const node of [dialog, dialog.locator(".local-file-body")]) assert(await noSidewaysScroll(node));
  await shoot(page, "table-viewer-" + device);
  await dialog.getByRole("button", {name: "Close", exact: true}).click();

  await checkZoom(page, mobile);
  if (!mobile) await checkAnnotations(page);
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
