const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const hits = page => page.locator("#search-results .search-hit");
const selectedBoard = page => page.locator("#desktop-list [aria-current='true'], #phone-list [aria-current='true']").first();

async function search(page, text) {
  await page.locator("#search-open").click();
  await page.locator("#search").waitFor();
  assert.ok(await page.locator("#search-input").evaluate(node => node === document.activeElement), "input has focus");
  await page.locator("#search-input").fill(text);
}

async function check(page, launch, width) {
  await page.goto(launch);
  await page.locator("#main .card, #main .hero-stat").first().waitFor();
  assert.equal(await page.locator("#search-open").isVisible(), true, "search button is visible");

  // A number finds the item on a board that is not selected, and Enter opens it there.
  await search(page, "#" + fixture.target.id);
  await hits(page).first().waitFor();
  const box = await page.locator("#search").boundingBox();
  assert.ok(box.x >= 0 && box.x + box.width <= width, "search box fits the viewport");
  const first = await hits(page).first().innerText();
  assert.match(first, new RegExp("#" + fixture.target.id));
  assert.match(first, /Open/);
  assert.match(first, /Billing/);
  await page.keyboard.press("Enter");
  await page.locator("#search").waitFor({ state: "hidden" });
  await page.locator("#decision-" + fixture.target.id).waitFor();
  assert.ok(await page.locator("#decision-" + fixture.target.id).isVisible());

  // Text finds open items before resolved ones, and a resolved result opens in history.
  await search(page, "DEPLOYMENT");
  await hits(page).nth(1).waitFor();
  assert.equal(await hits(page).count(), 2);
  assert.match(await hits(page).nth(0).innerText(), /Open/);
  assert.match(await hits(page).nth(1).innerText(), /Resolved/);
  await page.keyboard.press("ArrowDown");
  assert.equal(await hits(page).nth(1).getAttribute("aria-selected"), "true");
  await page.keyboard.press("Enter");
  await page.locator("#search").waitFor({ state: "hidden" });
  const link = page.locator("#decision-" + fixture.finished.id).getByRole("link", { name: "deployment notes" });
  assert.equal(await link.getAttribute("href"), "https://example.test/deployment");

  // Escape closes without navigating, and an unmatched query says so.
  await search(page, "zzz-no-such-item");
  await page.getByText("No items match.").waitFor();
  await page.keyboard.press("Escape");
  await page.locator("#search").waitFor({ state: "hidden" });

  // The slash key opens search when nothing is being typed.
  await page.locator("body").click({ position: { x: 1, y: 1 } });
  await page.keyboard.press("/");
  await page.locator("#search").waitFor();
  await page.keyboard.press("Escape");
}

async function main() {
  const browser = await chromium.launch({ executablePath: fixture.executablePath || undefined, timeout: 10_000 });
  try {
    for (const viewport of [{ width: 1200, height: 800, launch: fixture.desktop }, { width: 390, height: 780, launch: fixture.phone }]) {
      const page = await browser.newPage({ viewport, reducedMotion: "reduce" });
      page.setDefaultTimeout(6000);
      const errors = [];
      page.on("pageerror", error => errors.push(error.message));
      await check(page, viewport.launch, viewport.width);
      assert.deepEqual(errors, []);
      await page.close();
    }
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exit(1); });
