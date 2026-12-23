const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium, webkit } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const report = "~/.sketch/staging/x/report.html", large = "/tmp/large file.txt", refused = "/tmp/private.txt";
// Short previews. All but the refused one are shorter than their open menu.
const previews = {
  [report]: {json: {allowed: true, path: report, name: "report.html", kind: "text", size: 5, media_type: "text/plain"}},
  [large]: {json: {allowed: true, path: large, name: "large file.txt", kind: "other", size: 10_000_000, too_large: true}},
  [refused]: {status: 403, json: {reason: "Secret files are never shown"}},
};

async function check(page, launch, mobile) {
  await page.route("**/api/local-files/**", route => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith("/raw")) return route.fulfill({contentType: "text/plain", body: "short"});
    return route.fulfill(previews[url.searchParams.get("path")]);
  });
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  await page.goto(launch);
  const dialog = page.locator("dialog.local-file-viewer");
  const close = dialog.getByRole("button", {name: "Close", exact: true});
  const toggle = dialog.getByRole("button", {name: "File details"});
  const press = async locator => {
    const box = await locator.boundingBox();
    const point = [box.x + box.width / 2, box.y + box.height / 2];
    if (mobile) await page.touchscreen.tap(...point);
    else await page.mouse.click(...point);
  };

  if (fixture.screenshots) {
    await page.locator("code").first().waitFor();
    await page.screenshot({path: `${fixture.screenshots}/code-paths-${fixture.browser}-${mobile ? "phone" : "desktop"}.png`, fullPage: true});
  }

  for (const [path, settled] of [[report, "short"], [large, "Too large to preview."], [refused, "Secret files are never shown"]]) {
    const link = page.locator("code").getByRole("link", {name: path, exact: true});
    await press(link);
    await dialog.getByText(settled, {exact: true}).waitFor();
    const top = () => close.boundingBox().then(box => box.y);
    const before = await top();
    await press(toggle);
    // The reported case: the menu has made the dialog taller and moved the button.
    assert(path === refused || await top() < before - 1, path + ": the menu does not make the dialog taller");
    await press(close);
    await dialog.waitFor({state: "hidden", timeout: 2000}).catch(() => {
      assert.fail(`${path}: one press on close left the viewer open (${mobile ? "phone" : "desktop"})`);
    });
    assert(await link.evaluate(node => node === document.activeElement), path + ": focus did not return to the path");
  }
  assert.deepEqual(errors, []);
}

async function main() {
  const browser = fixture.browser === "webkit"
    ? await webkit.launch()
    : await chromium.launch({executablePath: fixture.executablePath || undefined});
  try {
    const failures = [];
    for (const [launch, mobile] of [[fixture.desktop, false], [fixture.mobile, true]]) {
      const page = await browser.newPage(mobile
        ? {viewport: {width: 390, height: 750}, isMobile: true, hasTouch: true}
        : {viewport: {width: 1200, height: 800}});
      page.setDefaultTimeout(5000);
      await check(page, launch, mobile).catch(error => failures.push(error.message));
    }
    assert.deepEqual(failures, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
