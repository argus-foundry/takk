const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));

async function shot(page, name) {
  if (!fixture.screenshots) return;
  fs.mkdirSync(fixture.screenshots, { recursive: true });
  await page.screenshot({ path: path.join(fixture.screenshots, name + ".png"), animations: "disabled" });
}

// Scrolls every scrollable box in the container to the same fraction of its range.
const scrollTo = (page, container, fraction) => page.evaluate(([container, fraction]) => {
  const root = document.querySelector(container);
  for (const node of [root, ...root.querySelectorAll("*")]) {
    if (/auto|scroll/.test(getComputedStyle(node).overflowY)) node.scrollTop = (node.scrollHeight - node.clientHeight) * fraction;
  }
}, [container, fraction]);

// The footer's box against its container, and every board row's visible (clipped) box against the footer.
const measure = (page, container) => page.evaluate(container => {
  const root = document.querySelector(container), footer = root.querySelector(".rail-footer");
  const foot = footer.getBoundingClientRect(), outer = root.getBoundingClientRect();
  const visible = node => {
    let { top, bottom } = node.getBoundingClientRect();
    for (let parent = node.parentElement; parent; parent = parent.parentElement) {
      if (getComputedStyle(parent).overflowY === "visible") continue;
      const box = parent.getBoundingClientRect();
      top = Math.max(top, box.top);
      bottom = Math.min(bottom, box.bottom);
    }
    return { top, bottom };
  };
  const rows = [...root.querySelectorAll(".rail-row, .rail-group, .rail-legend")];
  const colour = getComputedStyle(footer).backgroundColor, parts = colour.match(/[\d.]+/g);
  const last = rows.at(-1).getBoundingClientRect(), lastShown = visible(rows.at(-1));
  return {
    gap: outer.bottom - parseFloat(getComputedStyle(root).borderBottomWidth) - foot.bottom,
    overlaps: rows.filter(row => { const box = visible(row); return box.bottom - box.top > 0.5 && box.bottom > foot.top + 0.5; }).map(row => row.textContent.slice(0, 30)),
    colour, alpha: parts.length === 4 ? Number(parts[3]) : 1,
    lastWhole: Math.abs((lastShown.bottom - lastShown.top) - last.height) < 0.5,
    inside: foot.top >= outer.top && foot.right <= outer.right + 0.5 && foot.left >= outer.left - 0.5,
    shown: rows.filter(row => { const box = visible(row); return box.bottom - box.top > 20; }).length,
  };
}, container);

async function check(page, container, label) {
  for (const [where, fraction] of [["top", 0], ["middle", 0.5], ["bottom", 1]]) {
    await scrollTo(page, container, fraction);
    const m = await measure(page, container), at = `${label}, list at ${where}`;
    assert.ok(Math.abs(m.gap) <= 1, `${at}: footer sits ${m.gap}px above the bottom edge, want 0`);
    assert.deepEqual(m.overlaps, [], `${at}: board rows drawn under or below the footer`);
    assert.equal(m.alpha, 1, `${at}: footer background ${m.colour} is not opaque`);
    assert.ok(m.inside, `${at}: footer stays inside the sidebar`);
    assert.ok(m.shown >= 1, `${at}: the board list keeps room to show rows`);
    if (fraction === 1) assert.ok(m.lastWhole, `${at}: the last board can be scrolled fully into view`);
  }
}

async function open(browser, launch, viewport, phone) {
  const context = await browser.newContext({ viewport, isMobile: phone, hasTouch: phone, reducedMotion: "reduce" });
  const page = await context.newPage();
  page.on("pageerror", error => { throw error; });
  page.setDefaultTimeout(8000);
  await page.goto(launch);
  await page.locator(".lede h1").waitFor();
  if (phone) await page.locator("#drawer-trigger").click();
  await page.getByRole("switch", { name: /^Show empty boards/ }).waitFor();
  return page;
}

async function run(browser, name, launch, viewport, { phone = false, long = false, archived = false } = {}) {
  const page = await open(browser, launch, viewport, phone);
  const container = phone ? "#drawer" : "#rail", nav = page.locator(phone ? "#phone-nav" : "#desktop-nav");
  await check(page, container, name);
  if (long) {
    await scrollTo(page, container, 0.5);
    await shot(page, `rail-${name}`);
    // Choosing a board redraws the rail; the list keeps its place.
    if (!phone) {
      const offset = () => page.evaluate(() => Math.max(...[...document.querySelectorAll("#rail, #rail *")].map(node => node.scrollTop)));
      const before = await offset();
      assert.ok(before > 0, `${name}: the list scrolls`);
      await nav.getByRole("button", { name: /^Busy board 20,/ }).click();
      await page.locator(".lede h1", { hasText: "Busy board 20" }).waitFor();
      assert.ok(Math.abs(await offset() - before) <= 1, `${name}: choosing a board keeps the list where it was`);
    }
  } else {
    await shot(page, `rail-${name}`);
  }
  if (archived) {
    await nav.locator(".rail-archived summary").click();
    await nav.locator(".rail-archived li").first().waitFor();
    await check(page, container, `${name}, archived boards open`);
    const restore = nav.getByRole("button", { name: "Restore Old board 20" });
    await restore.scrollIntoViewIfNeeded();
    assert.ok(await restore.isVisible(), `${name}: every archived board can be reached`);
    await check(page, container, `${name}, archived list scrolled`);
    await shot(page, `rail-${name}-open`);
  }
  await page.context().close();
}

(async () => {
  const browser = await chromium.launch({ headless: true, executablePath: fixture.executablePath || undefined });
  try {
    const desktop = { width: 1280, height: 800 }, short = { width: 1280, height: 420 }, phone = { width: 390, height: 740 };
    await run(browser, "desktop-many", fixture.manyDesktop, desktop, { long: true });
    await run(browser, "phone-many", fixture.manyPhone, phone, { phone: true, long: true });
    await run(browser, "desktop-few", fixture.fewDesktop, desktop);
    await run(browser, "phone-few", fixture.fewPhone, phone, { phone: true });
    await run(browser, "desktop-archived", fixture.archivedDesktop, short, { archived: true });
    await run(browser, "phone-archived", fixture.archivedPhone, phone, { phone: true, archived: true });
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exit(1); });
