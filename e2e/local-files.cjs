const assert = require("node:assert/strict");
const fs = require("node:fs");
const nodePath = require("node:path");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const paths = ["/tmp/photo test.png", "~/readme.md", "/tmp/code.txt", "/tmp/large.txt", "/tmp/private.txt", "/tmp/page.html", "/tmp/a-very-long-report-name-that-has-to-be-truncated-in-the-bar.pdf"];
const files = new Map(paths.map((path, i) => [path, {
  path, allowed: true, name: path.split("/").at(-1), size: 512,
  kind: ["image", "markdown", "text", "text", "text", "html", "pdf"][i],
  media_type: ["image/png", "text/markdown", "text/plain", "text/plain", "text/plain", "text/html", "application/pdf"][i],
}]));

async function host(page) {
  const requestedRaw = [];
  await page.route("**/api/local-files/**", async route => {
    const url = new URL(route.request().url());
    const path = url.searchParams.get("path");
    const file = files.get(path);
    assert(file, "unexpected file " + path);
    assert.equal(route.request().method(), "GET");
    assert.match((await route.request().allHeaders()).cookie, /host_session=fixture/);
    if (url.pathname.endsWith("/meta")) {
      if (path === paths[4]) return route.fulfill({ status: 403, json: {reason: "Secret files are never shown"} });
      if (path === paths[3]) return route.fulfill({json: {...file, kind: "other", size: 10_000_000, too_large: true}});
      return route.fulfill({json: file});
    }
    requestedRaw.push(path);
    const body = {
      [paths[0]]: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aST8AAAAASUVORK5CYII=", "base64"),
      [paths[1]]: "# File viewer test\n\n**Notes** and [Guide](https://example.test/guide)\n\n[Neighbor](./neighbor.md)",
      [paths[2]]: "<tag> " + "long text ".repeat(200),
      [paths[5]]: '<p>Host HTML</p>',
      [paths[6]]: Buffer.from("%PDF-1.4\n%%EOF"),
    }[path];
    return route.fulfill({contentType: file.media_type, body});
  });
  return requestedRaw;
}

async function shoot(page, name) {
  if (!fixture.screenshots) return;
  fs.mkdirSync(fixture.screenshots, {recursive: true});
  await page.screenshot({path: nodePath.join(fixture.screenshots, name + ".png"), animations: "disabled"});
}

async function checkViewer(page, launch, mobile) {
  await page.context().addCookies([{
    name: "host_session", value: "fixture", domain: new URL(launch).hostname,
    path: "/api/local-files", httpOnly: true,
  }]);
  const raw = await host(page);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  await page.goto(launch);
  const dialog = page.getByRole("dialog");
  const link = path => page.getByRole("link", {name: path, exact: true});
  const device = mobile ? "phone" : "desktop";
  const press = locator => locator[mobile ? "tap" : "click"]();
  const toggle = dialog.getByRole("button", {name: "File details"});
  const menu = dialog.locator(".local-file-menu");
  const copy = dialog.getByRole("button", {name: "Copy path"});
  const close = () => press(dialog.getByRole("button", {name: "Close", exact: true}));
  const expanded = async value => {
    assert.equal(await toggle.getAttribute("aria-expanded"), String(value));
    assert.equal(await menu.isVisible(), value);
  };
  const open = async path => {
    await press(link(path));
    await dialog.getByRole("heading", {name: files.get(path).name, exact: true}).waitFor();
    await expanded(false);
  };
  const focused = locator => locator.evaluate(node => node === document.activeElement);
  const contained = () => dialog.evaluate(node => {
    const {left, right, top, bottom} = node.getBoundingClientRect();
    return left >= 0 && right <= innerWidth && top >= 0 && bottom <= innerHeight;
  });
  const offset = locator => locator.evaluate(node =>
    node.getBoundingClientRect().top - node.closest("dialog").getBoundingClientRect().top);
  // A press on the content, which for a frame never reaches the dialog's own listeners.
  const pressContent = async locator => {
    const box = await locator.boundingBox();
    const point = [box.x + 20, box.y + box.height - 20];
    if (mobile) await page.touchscreen.tap(...point);
    else await page.mouse.click(...point);
  };
  const themed = async name => {
    const theme = await page.evaluate(() => document.documentElement.dataset.theme);
    for (const [mode, value] of [["light", "sparse"], ["dark", "prism"]]) {
      await page.evaluate(value => { document.documentElement.dataset.theme = value; }, value);
      await shoot(page, `local-file-${name}-${device}-${mode}`);
    }
    await page.evaluate(value => { document.documentElement.dataset.theme = value; }, theme);
  };

  await open(paths[0]);
  const image = dialog.getByRole("img");
  await image.waitFor();
  await page.waitForFunction(() => document.querySelector("dialog[open] img")?.naturalWidth > 0);
  assert(await offset(image) <= 60, "image starts below one slim row");
  await themed("image");
  await press(toggle);
  await expanded(true);
  await dialog.getByText(paths[0], {exact: true}).waitFor();
  await dialog.getByText("512 byte").waitFor();
  await dialog.getByText("image/png").waitFor();
  assert(await focused(copy));
  await press(copy);
  await dialog.getByText("Path copied.").waitFor();
  assert.equal(await page.evaluate(() => navigator.clipboard.readText()), paths[0]);
  await press(toggle);
  await expanded(false);
  await press(toggle);
  await pressContent(image);
  await expanded(false);
  assert(await focused(toggle));
  // The 1x1 image is square: it fits narrower than the desktop modal, and fills the phone's.
  const zoom = dialog.getByRole("button", {name: "Zoom in"});
  if (mobile) {
    assert.equal(await zoom.count(), 0);
  } else {
    await press(toggle);
    await press(zoom);
    await expanded(false);
    await press(dialog.getByRole("button", {name: "Zoom out"}));
  }
  assert(await contained());
  if (mobile) {
    for (const control of [toggle, dialog.getByRole("button", {name: "Close", exact: true})]) {
      const box = await control.boundingBox();
      assert(box.width >= 44 && box.height >= 44, "touch target");
    }
  }
  await press(toggle);
  await page.keyboard.press("Escape");
  await expanded(false);
  assert(await dialog.isVisible());
  assert(await focused(toggle));
  await page.keyboard.press("Escape");
  await dialog.waitFor({state: "hidden"});
  assert(await focused(link(paths[0])));

  const view = page.getByRole("link", {name: "View: " + paths[1], exact: true});
  await press(view);
  const heading = dialog.getByRole("heading", {level: 1, name: "File viewer test", exact: true});
  await heading.waitFor();
  assert(await offset(heading) <= 70, "content starts at the top");
  await dialog.locator("strong").filter({hasText: "Notes"}).waitFor();
  assert.equal(await dialog.getByRole("link", {name: "Guide"}).getAttribute("href"), "https://example.test/guide");
  assert.equal(await dialog.getByRole("link", {name: "Neighbor"}).count(), 0);
  await dialog.getByText("[Neighbor](./neighbor.md)", {exact: true}).waitFor();
  await themed("markdown");
  // A short file must not clip the menu.
  await press(toggle);
  if (!mobile) {
    // Selecting the path can end outside the menu.
    const box = await menu.getByText(paths[1], {exact: true}).boundingBox();
    const y = box.y + box.height / 2;
    await page.mouse.move(box.x + box.width - 1, y);
    await page.mouse.down();
    await page.mouse.move(box.x - 200, y, {steps: 5});
    await page.mouse.up();
    await expanded(true);
    assert.match(await page.evaluate(() => getSelection().toString()), /readme/);
  }
  const openRaw = dialog.getByRole("link", {name: "Open in new tab"});
  assert.equal(new URL(await openRaw.getAttribute("href"), page.url()).searchParams.get("path"), paths[1]);
  assert(await menu.evaluate(node => node.scrollHeight <= node.clientHeight + 1), "menu is not clipped");
  await themed("menu");
  // Tabbing past the menu dismisses it.
  await page.keyboard.press("Tab");
  await expanded(true);
  await page.keyboard.press("Tab");
  await expanded(false);
  for (let i = 0; i < 8; i++) {
    await page.keyboard.press("Tab");
    assert(await dialog.evaluate(node => node.contains(document.activeElement)));
  }
  await page.mouse.click(1, 1);
  await dialog.waitFor({state: "hidden"});
  assert(await focused(view));

  await open(paths[2]);
  await dialog.locator("pre").getByText(/<tag>/).waitFor();
  const before = await dialog.locator("pre").evaluate(node => getComputedStyle(node).whiteSpace);
  await press(toggle);
  await press(dialog.getByRole("button", {name: "Wrap lines"}));
  await expanded(false);
  assert.notEqual(await dialog.locator("pre").evaluate(node => getComputedStyle(node).whiteSpace), before);
  await close();

  await open(paths[3]);
  await dialog.getByText("Too large to preview").waitFor();
  const download = dialog.getByRole("link", {name: "Open / download"});
  assert.equal(new URL(await download.getAttribute("href"), page.url()).searchParams.get("path"), paths[3]);
  assert.equal(await download.getAttribute("target"), "_blank");
  await dialog.locator(".local-file-body").getByText("large.txt", {exact: true}).waitFor();
  await dialog.locator(".local-file-body").getByText("10,000,000 byte").waitFor();
  await themed("too-large");
  await press(copy);
  await dialog.getByText("Path copied.").waitFor();
  await close();

  await open(paths[4]);
  await dialog.getByText("Secret files are never shown").waitFor();
  await copy.waitFor();
  assert.equal(await dialog.getByRole("link").count(), 0);
  await press(toggle);
  assert.equal(await dialog.getByRole("link").count(), 0);
  await close();

  for (const path of [paths[5], paths[6]]) {
    await open(path);
    const frame = dialog.locator("iframe");
    assert.equal(await frame.getAttribute("sandbox"), path === paths[5] ? "" : null);
    if (path === paths[5]) await frame.contentFrame().getByText("Host HTML").waitFor();
    assert(await offset(frame) <= 60, "frame starts below one slim row");
    assert((await frame.boundingBox()).height > page.viewportSize().height * 0.75, "frame fills the modal");
    assert(await contained());
    await press(toggle);
    await expanded(true);
    await pressContent(frame);
    await expanded(false);
    await close();
  }
  assert.deepEqual(raw.filter(path => path !== paths[6]), [paths[0], paths[1], paths[2], paths[5]]);
  assert.deepEqual(errors, []);
}

async function main() {
  const browser = await chromium.launch({executablePath: fixture.executablePath || undefined});
  try {
    const desktop = await browser.newPage({viewport: {width: 1200, height: 800}, permissions: ["clipboard-read", "clipboard-write"]});
    desktop.setDefaultTimeout(5000);
    await checkViewer(desktop, fixture.desktop, false);
    const mobile = await browser.newPage({viewport: {width: 390, height: 750}, isMobile: true, hasTouch: true, permissions: ["clipboard-read", "clipboard-write"]});
    mobile.setDefaultTimeout(5000);
    await checkViewer(mobile, fixture.mobile, true);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
