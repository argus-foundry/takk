const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const paths = ["/tmp/photo test.png", "~/readme.md", "/tmp/code.txt", "/tmp/large.txt", "/tmp/private.txt", "/tmp/page.html"];
const files = new Map(paths.map((path, i) => [path, {
  path, allowed: true, name: path.split("/").at(-1), size: 512,
  kind: ["image", "markdown", "text", "text", "text", "html"][i],
  media_type: ["image/png", "text/markdown", "text/plain", "text/plain", "text/plain", "text/html"][i],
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
      [paths[1]]: "**Notes** and [Guide](https://example.test/guide)\n\n[Neighbor](./neighbor.md)",
      [paths[2]]: "<tag> " + "long text ".repeat(200),
      [paths[5]]: '<p>Host HTML</p>',
    }[path];
    return route.fulfill({contentType: file.media_type, body});
  });
  return requestedRaw;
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
  const close = () => dialog.getByRole("button", {name: "Close", exact: true}).click();
  const open = async path => {
    await link(path)[mobile ? "tap" : "click"]();
    await dialog.getByRole("heading", {name: files.get(path).name}).waitFor();
  };
  await open(paths[0]);
  const image = dialog.getByRole("img");
  await image.waitFor();
  await page.waitForFunction(() => document.querySelector("dialog[open] img")?.naturalWidth > 0);
  await dialog.getByRole("button", {name: "Zoom in"}).click();
  await dialog.getByRole("button", {name: "Zoom out"}).waitFor();
  assert(await dialog.evaluate(node => {
    const {left, right, top, bottom} = node.getBoundingClientRect();
    return left >= 0 && right <= innerWidth && top >= 0 && bottom <= innerHeight;
  }));
  await page.keyboard.press("Escape");
  await dialog.waitFor({state: "hidden"});
  assert(await link(paths[0]).evaluate(node => node === document.activeElement));

  const view = page.getByRole("link", {name: "View: " + paths[1], exact: true});
  await view.click();
  await dialog.locator("strong").filter({hasText: "Notes"}).waitFor();
  assert.equal(await dialog.getByRole("link", {name: "Guide"}).getAttribute("href"), "https://example.test/guide");
  assert.equal(await dialog.getByRole("link", {name: "Neighbor"}).count(), 0);
  await dialog.getByText("[Neighbor](./neighbor.md)", {exact: true}).waitFor();
  for (let i = 0; i < 8; i++) {
    await page.keyboard.press("Tab");
    assert(await dialog.evaluate(node => node.contains(document.activeElement)));
  }
  await page.mouse.click(1, 1);
  await dialog.waitFor({state: "hidden"});
  assert(await view.evaluate(node => node === document.activeElement));

  await open(paths[2]);
  await dialog.locator("pre").getByText(/<tag>/).waitFor();
  const before = await dialog.locator("pre").evaluate(node => getComputedStyle(node).whiteSpace);
  await dialog.getByRole("button", {name: "Wrap lines"}).click();
  assert.notEqual(await dialog.locator("pre").evaluate(node => getComputedStyle(node).whiteSpace), before);
  await close();

  await open(paths[3]);
  await dialog.getByText("Too large to preview").waitFor();
  const download = dialog.getByRole("link", {name: "Open / download"});
  assert.equal(new URL(await download.getAttribute("href"), page.url()).searchParams.get("path"), paths[3]);
  assert.equal(await download.getAttribute("target"), "_blank");
  await close();

  await open(paths[4]);
  await dialog.getByText("Secret files are never shown").waitFor();
  await dialog.getByRole("button", {name: "Copy path"}).waitFor();
  assert.equal(await dialog.getByRole("link").count(), 0);
  await close();

  await open(paths[5]);
  const frame = dialog.locator("iframe");
  assert.equal(await frame.getAttribute("sandbox"), "");
  await frame.contentFrame().getByText("Host HTML").waitFor();
  await close();
  assert.deepEqual(raw, [paths[0], paths[1], paths[2], paths[5]]);
  assert.deepEqual(errors, []);
}

async function main() {
  const browser = await chromium.launch({executablePath: fixture.executablePath || undefined});
  try {
    const desktop = await browser.newPage({viewport: {width: 1200, height: 800}});
    desktop.setDefaultTimeout(5000);
    await checkViewer(desktop, fixture.desktop, false);
    const mobile = await browser.newPage({viewport: {width: 390, height: 750}, isMobile: true, hasTouch: true});
    mobile.setDefaultTimeout(5000);
    await checkViewer(mobile, fixture.mobile, true);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
