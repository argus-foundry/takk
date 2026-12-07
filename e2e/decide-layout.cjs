const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const escape = text => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
const row = (nav, name) => nav.getByRole("button", { name: new RegExp("^" + escape(name) + ",") });
const emptySwitch = nav => nav.getByRole("switch", { name: /^Show empty boards/ });
const trigger = page => page.getByRole("button", { name: "Board actions" });

async function eventually(check, message, timeout = 10000) {
  const end = Date.now() + timeout;
  for (;;) {
    try { return await check(); }
    catch (error) {
      if (Date.now() > end) throw new Error(message + ": " + error.message);
      await new Promise(resolve => setTimeout(resolve, 200));
    }
  }
}

async function shot(page, name) {
  if (!fixture.screenshots) return;
  fs.mkdirSync(fixture.screenshots, { recursive: true });
  await page.screenshot({ path: path.join(fixture.screenshots, name + ".png"), animations: "disabled" });
}

async function finish(page) {
  const response = await page.request.post(`${fixture.origin}/api/v1/boards/${fixture.history.id}/responses`, {
    headers: { Authorization: "Bearer " + fixture.human },
    data: { actions: [{ item_id: fixture.finished.id, expected_revision: fixture.finished.revision, action: "dismiss", action_id: "layout-finish" }] },
  });
  assert.equal(response.status(), 200);
  assert.equal((await response.json()).results[0].outcome, "resolved");
}

async function desktop(browser) {
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 }, reducedMotion: "reduce" });
  const page = await context.newPage();
  page.on("pageerror", error => { throw error; });
  page.setDefaultTimeout(8000);
  await finish(page);
  await page.goto(fixture.desktopLaunch);
  await page.locator(".lede h1").waitFor();
  const nav = page.locator("#desktop-nav");

  // The empty-boards control is a quiet switch at the bottom of the rail, not a board-shaped row.
  const toggle = emptySwitch(nav);
  assert.equal(await toggle.getAttribute("aria-checked"), "false");
  assert.equal(await toggle.getAttribute("aria-label"), "Show empty boards, 1");
  assert.equal(await nav.locator(".rail-row").filter({ hasText: /empty boards/ }).count(), 0, "not drawn as a board row");
  const lastRow = await nav.locator(".rail-row").last().boundingBox(), box = await toggle.boundingBox(), rail = await page.locator("#rail").boundingBox();
  assert.ok(box.y > lastRow.y + lastRow.height, "the switch sits below the boards");
  assert.ok(box.y + box.height <= rail.y + rail.height, "the switch stays inside the rail");
  assert.ok(rail.y + rail.height - (box.y + box.height) < 40, `the switch is pinned to the bottom of the rail, not under the board list (gap ${rail.y + rail.height - (box.y + box.height)}, rail ${rail.height}, last row bottom ${lastRow.y + lastRow.height - rail.y})`);
  assert.equal(await row(nav, "Quiet board").count(), 0);
  await toggle.focus();
  await page.keyboard.press("Space");
  await row(nav, "Quiet board").waitFor();
  assert.equal(await toggle.getAttribute("aria-checked"), "true");
  assert.ok(await toggle.evaluate(node => node === document.activeElement), "focus stays on the switch");
  await shot(page, "after-desktop-rail");
  await toggle.click();
  assert.equal(await row(nav, "Quiet board").count(), 0);

  // Show deferred appears only when something is deferred.
  assert.equal(await page.getByRole("button", { name: /deferred/ }).count(), 0, "no deferred items on the first board");
  await page.keyboard.press("d");
  assert.equal(await page.locator(".empty-state, .decision").first().isVisible(), true, "D does nothing without deferred items");
  assert.equal(await page.getByRole("button", { name: /deferred/ }).count(), 0);

  // The board menu is at the end of the toolbar, not beside the title.
  assert.equal(await page.locator(".board-title .board-actions-trigger").count(), 0);
  const menuButton = trigger(page), bar = await page.locator(".toolbar").boundingBox(), button = await menuButton.boundingBox();
  assert.ok(await page.locator(".toolbar .board-actions-trigger").count() === 1, "the menu lives in the toolbar");
  const inset = await page.locator(".toolbar").evaluate(node => parseFloat(getComputedStyle(node).paddingRight));
  assert.ok(button.x + button.width >= bar.x + bar.width - inset - 8, "the menu is at the right end");
  const tabs = await page.locator(".tabs").boundingBox();
  assert.ok(button.x > tabs.x + tabs.width, "the menu follows the tabs");

  // A board with nothing finished has only Remove board.
  await menuButton.click();
  assert.deepEqual(await page.getByRole("menuitem").allTextContents(), ["Remove board"]);
  assert.ok(await page.getByRole("menuitem", { name: "Remove board" }).evaluate(node => node === document.activeElement));
  await page.keyboard.press("Escape");
  assert.equal(await page.getByRole("menu").count(), 0, "Escape closes the menu");
  assert.ok(await menuButton.evaluate(node => node === document.activeElement), "focus returns to the menu button");
  assert.equal(await menuButton.getAttribute("aria-expanded"), "false");

  // Deferred items bring the button back; restoring the last one still lets you hide them.
  await row(nav, "Parked board").click();
  await page.locator(".lede h1", { hasText: "Parked board" }).waitFor();
  const show = page.getByRole("button", { name: "Show deferred (1)" });
  await show.click();
  await page.getByRole("heading", { name: "Parked update" }).waitFor();
  await shot(page, "after-desktop-toolbar");
  // The pill bar floats on the page: no backdrop at rest, a soft one only while stuck over scrolled content.
  const barLook = () => page.evaluate(() => { const t = document.querySelector(".toolbar"), c = getComputedStyle(t); return { bg: c.backgroundColor, shadow: c.boxShadow, stuck: t.hasAttribute("data-stuck") }; });
  const rest = await barLook();
  assert.ok(!rest.stuck && rest.bg === "rgba(0, 0, 0, 0)" && rest.shadow === "none", `toolbar at rest has no box: ${JSON.stringify(rest)}`);
  await shot(page, "toolbar-at-rest");
  await page.evaluate(() => { const filler = document.createElement("div"); filler.id = "e2e-filler"; filler.style.height = "3000px"; document.querySelector(".toolbar").parentElement.append(filler); document.querySelector(".board-column").scrollTop = 400; });
  await page.waitForFunction(() => document.querySelector(".toolbar").hasAttribute("data-stuck"));
  assert.equal((await barLook()).shadow, "none", "no hard border line while stuck");
  await shot(page, "toolbar-scrolled");
  await page.evaluate(() => { document.querySelector("#e2e-filler").remove(); document.querySelector(".board-column").scrollTop = 0; });
  await page.waitForFunction(() => !document.querySelector(".toolbar").hasAttribute("data-stuck"));
  await page.getByRole("button", { name: "Hide deferred (1)" }).click();
  assert.equal(await page.getByRole("heading", { name: "Parked update" }).count(), 0);

  // History lives in the menu, on a board that has finished items.
  await row(nav, "History board").click();
  await page.locator(".lede h1", { hasText: "History board" }).waitFor();
  assert.equal(await page.locator(".toolbar").getByRole("button", { name: /history/i }).count(), 0, "no history button in the toolbar");
  await trigger(page).click();
  assert.deepEqual(await page.getByRole("menuitem").allTextContents(), ["Show history", "Remove board"]);
  await page.keyboard.press("ArrowDown");
  assert.equal(await page.evaluate(() => document.activeElement.textContent), "Remove board");
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("Enter");
  await page.locator("#board-history").getByText("Finished update").waitFor();
  assert.equal(await page.getByRole("menu").count(), 0, "choosing an item closes the menu");
  assert.ok(await trigger(page).evaluate(node => node === document.activeElement));
  await trigger(page).click();
  assert.equal(await page.getByRole("menuitem").first().textContent(), "Hide history");
  await page.getByRole("menuitem", { name: "Hide history" }).click();
  assert.equal(await page.locator("#board-history").count(), 0);
  await trigger(page).click();
  await page.mouse.click(700, 600);
  assert.equal(await page.getByRole("menu").count(), 0, "an outside click closes the menu");

  // A host board with nothing finished has no menu at all.
  await row(nav, "Hosted").click();
  await page.locator(".lede h1", { hasText: "Hosted" }).waitFor();
  assert.equal(await trigger(page).count(), 0);

  // The wide header keeps its controls in the bar.
  assert.equal(await page.locator("#header-menu-btn").isVisible(), false);
  for (const id of ["#tally", "#settings-link", "#help-open"]) assert.equal(await page.locator(".bar " + id).isVisible(), true, id);
  assert.equal(await page.getByRole("link", { name: "Back to Argus" }).isVisible(), true);
  await context.close();
}

async function phone(browser) {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, reducedMotion: "reduce" });
  const page = await context.newPage();
  page.on("pageerror", error => { throw error; });
  page.setDefaultTimeout(8000);
  await page.goto(fixture.phoneLaunch);
  await page.locator(".lede h1").waitFor();
  const menu = page.getByRole("button", { name: "Menu" });
  await shot(page, "after-phone-board");

  // The crowded header controls fold into one menu; the pager stays.
  await menu.waitFor();
  assert.equal(await page.locator("#tally").isVisible(), false);
  assert.equal(await page.locator("#settings-link").isVisible(), false);
  assert.equal(await page.locator("#help-open").isVisible(), false);
  assert.equal(await page.getByRole("link", { name: "Back to Argus" }).count(), 0, "hidden until the menu opens");
  assert.equal(await page.locator("#decide-progress").isVisible(), true, "the board pager stays in the header");
  assert.equal(await menu.getAttribute("aria-expanded"), "false");
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "no horizontal scroll");

  await menu.tap();
  assert.equal(await menu.getAttribute("aria-expanded"), "true");
  const panel = page.getByRole("group", { name: "Page menu" });
  assert.match(await panel.locator("#tally").textContent(), /^\d+ queued · \d+ boards$/);
  assert.equal(await panel.getByRole("link", { name: "Back to Argus" }).getAttribute("href"), fixture.origin + "/app");
  assert.match(await panel.getByRole("link", { name: "Settings" }).getAttribute("href"), /^\/settings/);
  assert.ok(await panel.getByRole("button", { name: "Keyboard shortcuts" }).isVisible());
  assert.ok(await panel.evaluate(node => node.contains(document.activeElement)), "focus moves into the menu");
  const inside = await panel.boundingBox();
  assert.ok(inside.x >= 0 && inside.x + inside.width <= 390, "the menu fits the phone");
  await shot(page, "after-phone-menu");

  // Escape closes it and returns focus to the button.
  await page.keyboard.press("Escape");
  assert.equal(await panel.isVisible(), false);
  assert.ok(await menu.evaluate(node => node === document.activeElement));

  // The items work, and choosing one closes the menu.
  await menu.tap();
  await panel.getByRole("button", { name: "Keyboard shortcuts" }).tap();
  const shortcuts = page.getByRole("dialog", { name: "Keyboard shortcuts" });
  await shortcuts.waitFor();
  assert.equal(await panel.isVisible(), false);
  await shortcuts.getByRole("button", { name: "Close" }).tap();
  await eventually(async () => assert.ok(await menu.evaluate(node => node === document.activeElement)), "focus returns to the menu button");

  // Tabbing past the last item closes it; tapping outside closes it too.
  await menu.tap();
  await page.locator("#main").tap({ position: { x: 20, y: 300 } });
  assert.equal(await panel.isVisible(), false);

  // Board menu on a phone: the ⋯ ends the toolbar row and stays inside the viewport.
  await page.locator("#drawer-trigger").tap();
  await row(page.locator("#phone-nav"), "History board").tap();
  await page.locator(".lede h1", { hasText: "History board" }).waitFor();
  assert.equal(await page.locator(".board-title .board-actions-trigger").count(), 1, "on a phone the menu rides at the end of the title row");
  const title = await page.locator(".board-title").boundingBox(), phoneButton = await trigger(page).boundingBox();
  assert.ok(phoneButton.x + phoneButton.width >= title.x + title.width - 2, "right end of the row");
  await trigger(page).tap();
  const items = page.getByRole("menuitem");
  assert.deepEqual(await items.allTextContents(), ["Show history", "Remove board"]);
  const edge = await page.getByRole("menu").boundingBox();
  assert.ok(edge.x >= 0 && edge.x + edge.width <= 390, "the board menu fits the phone");
  await items.first().tap();
  await page.locator("#board-history").getByText("Finished update").waitFor();
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "no horizontal scroll");
  await shot(page, "after-phone-history");

  // Widening the window puts the controls back in the bar.
  await page.setViewportSize({ width: 900, height: 844 });
  await eventually(async () => assert.equal(await page.locator(".bar #tally").isVisible(), true), "tally returns to the bar");
  assert.equal(await menu.isVisible(), false);
  assert.equal(await page.locator(".bar #settings-link").isVisible(), true);
  assert.equal(await page.getByRole("link", { name: "Back to Argus" }).isVisible(), true);
  await context.close();
}

// [viewport width, whether the header folds into the Menu button]. Keep in step with narrowLaunches in layout_browser_test.go.
const NARROW_WIDTHS = [[520, true], [560, true], [600, true], [601, true], [720, true], [721, false], [800, false], [900, false]];

async function narrow(browser) {
  // A narrow desktop pane: the tab bar is in the page flow here, so whatever follows it must start
  // at or below its bottom edge (a leftover sticky `top` once pushed the bar over the first card).
  // The header folds into the Menu button at 720px and below (a Claude desktop app pane is 481-600px),
  // and shows every control above that.
  for (const [position, [width, folded]] of NARROW_WIDTHS.entries()) {
    const context = await browser.newContext({ viewport: { width, height: 800 }, reducedMotion: "reduce" });
    const page = await context.newPage();
    page.on("pageerror", error => { throw error; });
    page.setDefaultTimeout(8000);
    await page.goto(fixture.narrowLaunches[position]);
    await page.locator(".lede h1").waitFor();
    const clear = async what => {
      for (const scroll of [0, 300]) {
        await page.evaluate(y => document.querySelector(innerWidth <= 850 ? "#board-scroll" : ".board-column").scrollTo(0, y), scroll);
        const bar = await page.locator(".toolbar").boundingBox(), next = await page.locator(".toolbar + *").boundingBox();
        assert.ok(next.y >= bar.y + bar.height - 0.5, `${what} starts below the tab bar at ${width}px, scroll ${scroll} (content top ${next.y}, bar bottom ${bar.y + bar.height})`);
      }
      await page.evaluate(() => document.querySelector(innerWidth <= 850 ? "#board-scroll" : ".board-column").scrollTo(0, 0));
    };
    // Folded widths keep the product name and pager and move the rest into the Menu button; wider
    // ones keep every control in the bar. Either way the header fits on one line and clips nothing.
    assert.equal(await page.locator("#header-menu-btn").isVisible(), folded, `the header menu button is ${folded ? "shown" : "hidden"} at ${width}px`);
    for (const id of ["#settings-link", "#help-open", "#tally"]) assert.equal(await page.locator(".bar " + id).isVisible(), !folded, `${id} is ${folded ? "folded into the menu" : "in the bar"} at ${width}px`);
    assert.equal(await page.locator(".bar-in #return-link").isVisible(), !folded, `Back to Argus is ${folded ? "folded into the menu" : "in the bar"} at ${width}px`);
    await page.locator(".decide-progress").waitFor({ state: "visible" }).catch(async () => { await shot(page, `narrow-${width}-no-pager`); assert.fail(`the board pager is not in the header at ${width}px (${await page.locator(".lede h1").textContent()})`); });
    const crowded = await page.evaluate(() => {
      const tally = document.querySelector("#tally"), progress = document.querySelector(".decide-progress");
      return { tallyWraps: tally.getClientRects().length > 0 && tally.getBoundingClientRect().height > 32, progressClipped: progress.scrollWidth > progress.clientWidth + 1 };
    });
    assert.ok(!crowded.tallyWraps, `the queued/boards tally wraps at ${width}px`);
    assert.ok(!crowded.progressClipped, `the Question n of m pager is cut off at ${width}px`);
    for (const id of ["#copy", "#review", "#submit", "#submit-close"]) assert.ok(await page.locator(id).isVisible(), `${id} is visible at ${width}px`);
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `no horizontal scroll at ${width}px`);
    const apart = async (selector, what) => {
      const boxes = [];
      for (const node of await page.locator(selector).all()) if (await node.isVisible()) boxes.push(await node.boundingBox());
      for (let a = 0; a < boxes.length; a++) {
        assert.ok(boxes[a].x >= -0.5 && boxes[a].x + boxes[a].width <= width + 0.5, `${what} item ${a} fits the width at ${width}px`);
        for (let b = a + 1; b < boxes.length; b++) {
          const overlap = boxes[a].x < boxes[b].x + boxes[b].width - 0.5 && boxes[b].x < boxes[a].x + boxes[a].width - 0.5 && boxes[a].y < boxes[b].y + boxes[b].height - 0.5 && boxes[b].y < boxes[a].y + boxes[a].height - 0.5;
          assert.ok(!overlap, `${what} items ${a} and ${b} overlap at ${width}px`);
        }
      }
    };
    const covered = await page.evaluate(() => {
      const bar = document.querySelector(".bar").getBoundingClientRect(), title = document.querySelector(".lede h1").getBoundingClientRect();
      return bar.bottom - title.top;
    });
    assert.ok(covered <= 0.5, `the header covers the board title by ${covered}px at ${width}px`);
    await apart(".bar-in > *", "the header");
    await apart("#queue-actions > *", "the footer buttons");
    const tabs = page.getByRole("tab");
    for (let index = 0; index < await tabs.count(); index++) {
      await tabs.nth(index).click();
      await shot(page, `narrow-${width}-tab-${index}`);
      await clear(`the content of tab ${index}`);
    }
    // The sent banner: dismiss the plain update and submit.
    await page.getByRole("tab", { name: /^FYIs/ }).click();
    await page.getByRole("button", { name: /^Dismiss/ }).first().click();
    await page.locator("#submit:not([disabled])").click();
    await page.locator(".submit-note").waitFor();
    await shot(page, `narrow-${width}-sent`);
    await clear("the sent banner");
    await context.close();
  }
}

async function main() {
  const browser = await chromium.launch({ executablePath: fixture.executablePath || undefined, timeout: 10_000 });
  try {
    await desktop(browser);
    await phone(browser);
    await narrow(browser);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
