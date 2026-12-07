const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));

async function open(browser, url, viewport, shot) {
  const page = await browser.newPage({ viewport, reducedMotion: "reduce" });
  page.setDefaultTimeout(6000);
  await page.goto(url);
  const notice = page.locator("#release");
  await notice.waitFor();
  assert.match(await notice.locator(".release-text").innerText(), /^v1\.5\.0 is available\. Run .+ update/);
  const card = page.locator("#main section.decision").first();
  await card.waitFor();
  const above = await notice.boundingBox();
  const below = await card.boundingBox();
  assert.ok(above.y + above.height <= below.y, "the notice covers board content");
  assert.ok(above.height < 90, "the notice is not unobtrusive: " + above.height);
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "the page scrolls sideways");
  if (fixture.screenshots) await page.screenshot({ path: path.join(fixture.screenshots, shot) });
  return page;
}

async function main() {
  const browser = await chromium.launch({ executablePath: fixture.executablePath || undefined, timeout: 10_000 });
  try {
    await open(browser, fixture.phoneLaunch, { width: 390, height: 760 }, "update-notice-phone.png");
    const page = await open(browser, fixture.desktopLaunch, { width: 1200, height: 760 }, "update-notice-desktop.png");
    await page.getByRole("button", { name: "Dismiss update notice" }).click();
    await page.locator("#release").waitFor({ state: "hidden" });
    const answered = page.waitForResponse(response => response.url().endsWith("/api/v1/release"));
    await page.reload();
    await answered;
    await page.locator("#main section.decision").first().waitFor();
    assert.ok(await page.locator("#release").isHidden(), "a dismissed notice came back");
  } finally {
    await browser.close();
  }
}
main().catch(error => { console.error(error); process.exit(1); });
