const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const probe = process.env.TAKK_FOOTER_PROBE === "1";

// CSS-pixel sizes: the iPhone Duo-class landscape report (2576x1812 device pixels at 2x), phones and
// tablets in both orientations, and desktop widths either side of the 850px breakpoint.
const sizes = [
  { name: "duo-landscape", width: 1288, height: 906, dpr: 2, touch: true },
  { name: "duo-portrait", width: 906, height: 1288, dpr: 2, touch: true },
  { name: "phone-portrait", width: 390, height: 844, dpr: 3, touch: true },
  { name: "phone-landscape", width: 844, height: 390, dpr: 3, touch: true },
  { name: "small-phone", width: 320, height: 568, dpr: 2, touch: true },
  { name: "tablet-portrait", width: 820, height: 1180, dpr: 2, touch: true },
  { name: "tablet-landscape", width: 1180, height: 820, dpr: 2, touch: true },
  { name: "duo-insets", width: 1288, height: 906, dpr: 2, touch: true, insets: { top: 60, bottom: 45, left: 0, right: 0 } },
  { name: "phone-insets", width: 390, height: 844, dpr: 3, touch: true, insets: { top: 47, bottom: 34, left: 0, right: 0 } },
  { name: "desktop", width: 1280, height: 900, dpr: 1, touch: false },
  { name: "desktop-short", width: 1280, height: 500, dpr: 1, touch: false },
];

async function measure(page) {
  return page.evaluate(() => {
    const q = document.querySelector("#queue").getBoundingClientRect();
    const scroller = document.scrollingElement;
    const lastCard = [...document.querySelectorAll("section.decision")].pop();
    return {
      innerHeight, queueTop: q.top, queueBottom: q.bottom, queueHeight: q.height,
      barTop: document.querySelector(".bar").getBoundingClientRect().top,
      docScrolls: scroller.scrollHeight > scroller.clientHeight,
      lastBottom: lastCard ? lastCard.getBoundingClientRect().bottom : null,
    };
  });
}

// Scroll every scrollable region to its end, then read where the last card sits.
async function scrollToEnd(page) {
  await page.evaluate(() => {
    document.scrollingElement.scrollTop = document.scrollingElement.scrollHeight;
    const pane = document.querySelector("#board-scroll");
    if (pane) pane.scrollTop = pane.scrollHeight;
  });
  await page.waitForTimeout(100);
}

async function main() {
  const browser = await chromium.launch(fixture.executablePath ? { executablePath: fixture.executablePath } : {});
  try {
    for (const [index, size] of sizes.entries()) {
      const context = await browser.newContext({
        viewport: { width: size.width, height: size.height }, deviceScaleFactor: size.dpr,
        isMobile: size.touch, hasTouch: size.touch, reducedMotion: "reduce",
      });
      const page = await context.newPage();
      if (size.insets) await (await context.newCDPSession(page)).send("Emulation.setSafeAreaInsetsOverride", { insets: size.insets });
      page.on("pageerror", error => { throw error; });
      page.setDefaultTimeout(8000);
      await page.goto(fixture.launches[index]);
      await page.locator("section.decision").first().waitFor();
      const label = size.name + " " + size.width + "x" + size.height;

      const top = await measure(page);
      if (probe) console.log(label, "top", JSON.stringify(top));
      if (fixture.screenshots) {
        fs.mkdirSync(fixture.screenshots, { recursive: true });
        await page.screenshot({ path: path.join(fixture.screenshots, "footer-" + size.name + "-top.png"), animations: "disabled" });
      }
      assert.ok(Math.abs(top.queueBottom - top.innerHeight) <= 1, label + ": the action bar sits at the bottom of the viewport, bottom " + top.queueBottom + " of " + top.innerHeight);
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), label + ": no horizontal scroll");

      await scrollToEnd(page);
      const end = await measure(page);
      if (probe) console.log(label, "end", JSON.stringify(end));
      if (fixture.screenshots) await page.screenshot({ path: path.join(fixture.screenshots, "footer-" + size.name + "-end.png"), animations: "disabled" });
      assert.ok(Math.abs(end.queueBottom - end.innerHeight) <= 1, label + ": the action bar stays at the bottom after scrolling, bottom " + end.queueBottom + " of " + end.innerHeight);
      assert.ok(Math.abs(end.barTop) <= 1, label + ": the header sits at the top of the viewport, top " + end.barTop);
      assert.ok(end.lastBottom <= end.queueTop + 1, label + ": the last card ends above the action bar, card bottom " + end.lastBottom + " bar top " + end.queueTop);
      await context.close();
    }
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exit(1); });
