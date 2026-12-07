// Plays the product site's "try the board" demo (docs/site/demo) in Chromium:
// the happy path on a desktop, each board submitted on its own from the
// keyboard, a visitor going out of order on a phone with reduced motion, Skip
// tour, and Start over.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));

async function eventually(check, message, timeout = 15000) {
  const end = Date.now() + timeout;
  for (;;) {
    try { return await check(); }
    catch (error) {
      if (Date.now() > end) throw new Error(message + ": " + error.message);
      await new Promise(resolve => setTimeout(resolve, 150));
    }
  }
}

async function shot(page, name) {
  if (!fixture.screenshots) return;
  fs.mkdirSync(fixture.screenshots, { recursive: true });
  await page.screenshot({ path: path.join(fixture.screenshots, "site-demo-" + name + ".png") });
}

async function open(browser, options) {
  const page = await browser.newPage(options);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  page.on("console", message => { if (message.type() === "error") errors.push(message.text()); });
  await page.goto(fixture.url);
  const stage = page.locator(".demo-stage");
  await stage.scrollIntoViewIfNeeded();
  // Put the stage just under the sticky site header, as a visitor scrolling to it would.
  await page.evaluate(() => {
    const header = document.querySelector(".site-header").getBoundingClientRect().height;
    scrollTo(0, document.querySelector(".try").getBoundingClientRect().top + scrollY - header - 8);
  });
  const frame = page.frameLocator(".demo-frame");
  await frame.locator("#decision-1").waitFor({ timeout: 10000 });
  return { page, stage, frame, errors };
}

// The tip inside the frame names the step it points at.
async function expectStep({ frame }, step) {
  await eventually(async () => {
    assert.equal(await frame.locator(".demo-tip").getAttribute("data-step"), step, "tour step");
    if (step) assert.equal(await frame.locator(".demo-tip").getAttribute("data-show"), "");
  }, "tour step " + step);
}

// Decide ignores clicks while a picked answer animates into the queue.
async function settled({ frame }) {
  await frame.locator("body:not([data-answering])").waitFor();
}

// What the agents received, then the board in its new theme with the way out.
// The terminals keep their text after they close, until Start over.
async function expectFinale({ page, stage, frame }, choice, timeout) {
  const [setup, appearance] = await page.locator(".demo-panes .term-body").all();
  await eventually(async () => {
    const one = await setup.textContent(), two = await appearance.textContent();
    assert.match(one, /board_answers/);
    assert.match(one, /"summary": "Item 1 resolved \(done\): Mark the setup task as complete\\n"/);
    assert.match(one, /board_acknowledge/);
    assert.match(two, /"summary": "Item 2 resolved \(answer\): Which theme should your board use\?\\n"/);
    assert.match(two, new RegExp(`"choice": "${choice}"`));
    assert.match(two, new RegExp(`theme_install \\(MCP\\)\\(name: "board-${choice}"`));
  }, "agent messages", timeout);
  await eventually(async () => assert.equal(await stage.getAttribute("data-phase"), "end"), "end of the demo", timeout);
  assert.equal(await frame.locator("html").getAttribute("data-theme"), choice);
  assert.ok(await page.getByRole("button", { name: "Start over" }).isVisible());
  // Nothing on the board is pointed at any more, so none of its tooltips show.
  await page.waitForTimeout(600);
  assert.equal(await boardTooltip(frame), "", "a board tooltip is showing at the end");
  assert.equal(await page.locator(".demo-stage canvas").count(), 0, "a leftover effects layer");
}

async function noSideways(page) {
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "the page scrolls sideways");
}

async function desktop(browser) {
  const demo = await open(browser, { viewport: { width: 1280, height: 860 } });
  const { page, stage, frame } = demo;
  await noSideways(page);
  // Only the ready-made answers.
  assert.equal(await frame.locator(".note").first().isVisible(), false);
  await expectStep(demo, "done");
  await shot(page, "desktop-1-done");
  await frame.locator('#decision-1 [data-response="done"]').click();
  await expectStep(demo, "board-2");
  await settled(demo);
  await shot(page, "desktop-2-board");
  await frame.locator('#desktop-nav .rail-row[data-role="2"]').click();
  await expectStep(demo, "tab-decision");
  await frame.getByRole("tab", { name: /^Decisions/ }).click();
  await expectStep(demo, "choose");
  // The board scrolls the first option into view and the tip leaves the question readable.
  await eventually(async () => assert.ok(await frame.locator("body").evaluate(() => {
    const tip = document.querySelector(".demo-tip").getBoundingClientRect();
    const option = document.querySelector("#decision-2 .opt").getBoundingClientRect();
    const question = document.querySelector("#decision-2 h2, #decision-2 h3").getBoundingClientRect();
    const apart = (a, b) => a.right <= b.left || b.right <= a.left || a.bottom <= b.top || b.bottom <= a.top;
    return option.top >= 0 && option.top < innerHeight - 40 && apart(tip, question) && apart(tip, option);
  })), "the choose tip covers the question or the option is out of view");
  assert.equal(await frame.locator(".opt.other").isVisible(), false);
  assert.equal(await frame.locator(".opt:not(.other)").count(), 2);
  await shot(page, "desktop-3-choose");
  await frame.locator('#decision-2 .opt input[value="terminal"]').click({ force: true });
  await expectStep(demo, "submit");
  await settled(demo);
  await shot(page, "desktop-4-submit");
  await frame.locator("#submit").click();
  await expectStep(demo, "");
  await eventually(async () => assert.equal(await stage.getAttribute("data-phase"), "agents"), "agent panes", 5000);
  const typing = Date.now();
  await page.waitForTimeout(1200);
  await shot(page, "desktop-5-agents");
  // Both terminals finish in about 4 seconds (they took about 8 before).
  await page.locator('.demo-stage[data-phase="theme"]').waitFor({ timeout: 6000 });
  assert.ok(Date.now() - typing < 5500, "the terminals play too slowly");
  // The board blurs out of the old theme and back into the new one.
  await page.locator(".demo-stage.morphing").waitFor({ timeout: 2000 });
  assert.equal(await frame.locator("html").getAttribute("data-theme"), "prism");
  await page.locator(".demo-stage:not(.morphing)").waitFor({ timeout: 2000 });
  assert.equal(await frame.locator("html").getAttribute("data-theme"), "terminal");
  assert.equal(await stage.getAttribute("data-phase"), "theme");
  await page.waitForTimeout(250);
  await shot(page, "desktop-5b-theme");
  await eventually(async () => assert.equal(await stage.getAttribute("data-phase"), "end"), "end of the demo", 5000);
  await expectFinale(demo, "terminal", 5000);
  await shot(page, "desktop-6-end");

  // Nothing resets on its own.
  await page.waitForTimeout(1500);
  assert.equal(await stage.getAttribute("data-phase"), "end");
  await page.getByRole("button", { name: "Start over" }).click();
  assert.equal(await stage.getAttribute("data-phase"), "board");
  assert.equal(await page.locator(".demo-panes").isHidden(), true);
  assert.equal(await page.locator(".demo-end").isHidden(), true);
  await frame.locator("#decision-1").waitFor();
  await expectStep(demo, "done");
  assert.equal(await frame.locator("html").getAttribute("data-theme"), "prism");
  assert.deepEqual(await frame.locator("#desktop-nav .rail-row .row-name").allTextContents(), ["Setup", "Appearance"]);

  // Skip tour hides the tips; the demo still plays.
  await page.getByRole("button", { name: "Skip tour" }).click();
  await expectStep(demo, "");
  assert.deepEqual(demo.errors, []);
  await page.close();
}

async function phone(browser) {
  const demo = await open(browser, {
    viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2, reducedMotion: "reduce",
  });
  const { page, frame } = demo;
  await noSideways(page);
  // The demo fits below the sticky site header.
  const fits = await page.evaluate(() => {
    const header = document.querySelector(".site-header").getBoundingClientRect();
    const stage = document.querySelector(".demo-stage").getBoundingClientRect();
    return stage.top >= header.bottom - 1 && stage.bottom <= innerHeight + 1;
  });
  assert.ok(fits, "the demo is hidden behind the header or below the screen");
  await expectStep(demo, "done");
  await shot(page, "phone-1-done");

  // Out of order: answer the decision first, then go back for the action.
  await frame.locator("#drawer-trigger").click();
  await expectStep(demo, "board-1");
  await eventually(async () => assert.match(await frame.locator(".demo-tip").textContent(), /^Choose Setup/), "tip inside the board list");
  await frame.locator('#phone-nav .rail-row[data-role="2"]').click();
  await expectStep(demo, "board-1");
  await frame.getByRole("tab", { name: /^Decisions/ }).click();
  await frame.locator('#decision-2 .opt input[value="springtime"]').click({ force: true });
  await expectStep(demo, "board-1");
  await settled(demo);
  await shot(page, "phone-2-back");
  await frame.locator("#drawer-trigger").click();
  await expectStep(demo, "board-1");
  await eventually(async () => assert.match(await frame.locator(".demo-tip").textContent(), /^Choose Setup/), "tip inside the board list");
  await shot(page, "phone-3-drawer");
  await frame.locator('#phone-nav .rail-row[data-role="1"]').click();
  // Decide keeps the tab you were on, so the tour asks for Actions first.
  await expectStep(demo, "tab-action");
  await frame.getByRole("tab", { name: /^Actions/ }).click();
  await expectStep(demo, "done");
  await frame.locator('#decision-1 [data-response="done"]').click();
  await expectStep(demo, "submit");
  await settled(demo);
  await shot(page, "phone-4-submit");
  await frame.locator("#submit").click();
  await eventually(async () => assert.equal(await demo.stage.getAttribute("data-phase"), "agents"), "agent panes", 5000);
  const [one, two] = await page.locator(".demo-panes .term").all();
  const [a, b] = [await one.boundingBox(), await two.boundingBox()];
  assert.ok(b.y >= a.y + a.height - 1, "terminal panes are not stacked");
  await page.waitForTimeout(600);
  await shot(page, "phone-5-agents");
  await expectFinale(demo, "springtime", 15000);
  await shot(page, "phone-6-end");
  await page.getByRole("button", { name: "Start over" }).click();
  await expectStep(demo, "done");
  assert.equal(await frame.locator("html").getAttribute("data-theme"), "prism");

  // In order this time: the tip on the list button gives way to one on the row.
  await frame.locator('#decision-1 [data-response="done"]').click();
  await expectStep(demo, "board-2");
  await settled(demo);
  assert.match(await frame.locator(".demo-tip").textContent(), /^Now open the Appearance board/);
  await frame.locator("#drawer-trigger").click();
  await eventually(async () => assert.match(await frame.locator(".demo-tip").textContent(), /^Choose Appearance/), "tip on the Appearance row");
  // The list clips what overflows it, so the tip on its last row must fit inside.
  await eventually(async () => assert.ok(await frame.locator("#drawer").evaluate(drawer => {
    const box = drawer.getBoundingClientRect(), tip = drawer.querySelector(".demo-tip")?.getBoundingClientRect();
    return !!tip && tip.top >= box.top - 1 && tip.bottom <= box.bottom + 1;
  }), "inside"), "the tip is cut off by the board list");
  assert.deepEqual(demo.errors, []);
  await page.close();
}

// Decide's own hover tooltip, as the visitor sees it.
async function boardTooltip(frame) {
  return frame.locator("#tip").evaluate(node => node.dataset.show === "true" && getComputedStyle(node).visibility === "visible" ? node.textContent : "");
}

// Another way through: board 2 first, each board submitted on its own with the
// keyboard, Decide's tooltips giving way to the tour, and the frame's name.
async function otherRoute(browser) {
  const demo = await open(browser, { viewport: { width: 1280, height: 860 } });
  const { page, stage, frame } = demo;

  // The frame is named for screen readers without a title, which browsers
  // also show as a hover tooltip over the whole board.
  assert.equal(await page.locator(".demo-frame").getAttribute("title"), null);
  const cdp = await page.context().newCDPSession(page);
  const { nodes } = await cdp.send("Accessibility.getFullAXTree");
  const named = nodes.filter(node => node.role?.value === "Iframe").map(node => node.name?.value);
  assert.deepEqual(named, ["Takk demo: the real board with two made-up items to answer"]);

  // Only the tour's tip shows over its target; other buttons keep their tooltips.
  await expectStep(demo, "done");
  await frame.locator('#decision-1 [data-response="done"]').hover();
  await page.waitForTimeout(800);
  assert.equal(await boardTooltip(frame), "", "the board's tooltip shows over the tour's target");
  await frame.locator("#help-open").hover();
  await eventually(async () => assert.match(await boardTooltip(frame), /Keyboard shortcuts/), "tooltip away from the tour's target");

  await frame.locator('#desktop-nav .rail-row[data-role="2"]').click();
  await frame.getByRole("tab", { name: /^Decisions/ }).click();
  await frame.locator('#decision-2 .opt:has(input[value="springtime"]) .opt-label').click();
  await settled(demo);
  // Picking an option moves focus to its card, which Decide would open on Enter.
  assert.equal(await frame.locator("#decision-2").evaluate(card => card.contains(document.activeElement)), true);
  await page.keyboard.press("Meta+Enter");
  const board = page.frames().find(f => f.url().includes("/demo/decide.html"));
  await eventually(async () => assert.equal((await board.evaluate(() => TakkDemo.sent())).choice, "springtime"), "board 2 sent on its own");
  assert.equal(await stage.getAttribute("data-phase"), "board");
  await expectStep(demo, "board-1");

  // Decide ignores the rail until it has refreshed after the submit.
  await eventually(async () => {
    await frame.locator('#desktop-nav .rail-row[data-role="1"]').click();
    assert.equal(await frame.locator("#main .hero-stat[data-board]").getAttribute("data-board"), "1");
  }, "back to Setup");
  await expectStep(demo, "tab-action");
  await frame.getByRole("tab", { name: /^Actions/ }).click();
  await frame.locator('#decision-1 [data-response="done"]').click();
  await settled(demo);
  await expectStep(demo, "submit");
  await frame.locator("#submit").hover();
  await page.waitForTimeout(800);
  assert.equal(await boardTooltip(frame), "", "the board's tooltip shows over Submit");
  await page.keyboard.press("Control+Enter");
  await expectFinale(demo, "springtime", 15000);
  assert.deepEqual(demo.errors, []);
  await page.close();
}

async function main() {
  const browser = await chromium.launch({ executablePath: fixture.executablePath || undefined, timeout: 10_000 });
  try {
    await desktop(browser);
    await otherRoute(browser);
    await phone(browser);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
