const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const desktopSize = { width: 1280, height: 900 };
const phoneSize = { width: 390, height: 844 };
const escape = text => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
const row = (nav, name) => nav.getByRole("button", { name: new RegExp("^" + escape(name) + ",") });
const fold = nav => nav.getByRole("switch", { name: /^Show empty boards/ });
// "off 2" or "on 2": whether empty boards are shown, and how many boards the switch covers.
const foldState = async nav => (await fold(nav).getAttribute("aria-checked") === "true" ? "on " : "off ") + await fold(nav).locator(".fold-count").textContent();
const dots = nav => nav.locator(".queued-dot:not(.off)");
const archived = nav => nav.locator(".rail-archived");

async function eventually(check, message, timeout = 15000) {
  const end = Date.now() + timeout;
  for (;;) {
    try { return await check(); }
    catch (error) {
      if (Date.now() > end) throw new Error(message + ": " + error.message);
      await new Promise(resolve => setTimeout(resolve, 200));
    }
  }
}

async function railNames(nav) {
  return nav.locator(".rail-row .row-name").allTextContents();
}

async function shot(locator, name) {
  if (!fixture.screenshots) return;
  fs.mkdirSync(fixture.screenshots, { recursive: true });
  await locator.screenshot({ path: path.join(fixture.screenshots, name + ".png"), animations: "disabled" });
}

async function respondAs(page, token, boardID, item, action) {
  const response = await page.request.post(`${fixture.origin}/api/v1/boards/${boardID}/responses`, {
    headers: { Authorization: "Bearer " + token },
    data: { actions: [{ item_id: item.id, expected_revision: item.revision, action, action_id: `e2e-${action}-${item.id}` }] },
  });
  assert.equal(response.status(), 200);
  const { results } = await response.json();
  assert.equal(results[0].outcome, "resolved", JSON.stringify(results));
}

async function removeBoard(page, name) {
  await page.getByRole("button", { name: "Board actions" }).click();
  await page.getByRole("menuitem", { name: "Remove board" }).click();
  const confirm = page.getByRole("group", { name: "Remove board" });
  await confirm.waitFor();
  assert.equal(await confirm.locator("p").textContent(),
    `Archive ${name}? It leaves the rail. Its items and history are kept, and an agent posting to it brings it back.`);
  return confirm;
}

async function desktop(browser) {
  const context = await browser.newContext({ viewport: desktopSize, reducedMotion: "reduce" });
  // A queued draft saved by an earlier installation for the same board and item IDs.
  const stale = {
    [`${fixture.mainBoard}:${fixture.main.id}`]: {
      role: fixture.mainBoard, boardName: "Old board",
      item: { ...fixture.main, created_at: "2020-01-01T00:00:00Z" },
      draft: { choice: "gradual", action: "", note: "", annotations: [] },
    },
  };
  await context.addInitScript(drafts => {
    if (sessionStorage.getItem("e2e-seeded")) return;
    sessionStorage.setItem("e2e-seeded", "1");
    localStorage.setItem("review.port.drafts.reviewer", JSON.stringify(drafts));
  }, stale);
  const page = await context.newPage();
  page.on("pageerror", error => console.error(error));
  page.setDefaultTimeout(8000);
  await page.goto(fixture.desktopLaunch);
  await page.locator("#decision-" + fixture.main.id).waitFor();
  const nav = page.locator("#desktop-nav"), tally = page.locator("#tally");

  // The stale draft is discarded: real count, nothing queued, no dot.
  assert.match(await tally.textContent(), /^0 queued/);
  assert.equal(await dots(nav).count(), 0);
  const mainRow = nav.locator(`.rail-row[data-role="${fixture.mainBoard}"]`);
  assert.equal(await mainRow.locator(".seg.decision").textContent(), "1");
  assert.equal(await page.locator(`#decision-${fixture.main.id}`).getByRole("radio", { checked: true }).count(), 0);

  // Empty boards fold; the parent of a visible child stays as a heading.
  assert.equal(await foldState(nav), "off 1", "the Team heading is shown, so it is not counted");
  assert.equal(await fold(nav).getAttribute("aria-checked"), "false");
  assert.equal(await row(nav, "Quiet board").count(), 0);
  assert.equal(await nav.locator(".rail-context .row-name").allTextContents().then(n => n.join()), "Team");
  assert.ok(await row(nav, "Parked board").isVisible(), "a board with only deferred items counts as open");
  await shot(page.locator("#rail"), "rail-collapsed-prism");

  // Items created and then closed elsewhere leave no dot and fold the board.
  await row(nav, "Closing board").click();
  await page.getByRole("tab", { name: /^FYIs,/ }).click();
  await page.locator("#decision-" + fixture.notes.id).getByRole("button", { name: "Dismiss", exact: true }).click();
  assert.match(await tally.textContent(), /^1 queued/);
  assert.equal(await dots(nav).count(), 1);
  await page.locator("body:not([data-answering])").waitFor();
  await mainRow.click();
  await page.locator(".lede h1", { hasText: "trial" }).waitFor();
  await respondAs(page, fixture.human, fixture.closing.id, fixture.notes, "dismiss");
  await eventually(async () => assert.equal(await row(nav, "Closing board").count(), 0), "closed board did not fold");
  assert.equal(await foldState(nav), "off 2");
  assert.equal(await dots(nav).count(), 0);
  assert.match(await tally.textContent(), /^0 queued/);

  // Expanding shows them in place, in order, and survives a reload.
  await fold(nav).click();
  assert.equal((await foldState(nav)).split(" ")[0], "on");
  assert.equal(await fold(nav).getAttribute("aria-checked"), "true");
  const names = await railNames(nav);
  for (const [before, after] of [["Quiet board", "Closing board"], ["Closing board", "Parked board"], ["Team", "Team child"], ["Team child", "Hosted"]]) {
    assert.ok(names.indexOf(before) >= 0 && names.indexOf(before) < names.indexOf(after), `${before} before ${after} in ${names}`);
  }
  assert.equal(await row(nav, "Quiet board").locator(".seg.zero").count(), await row(nav, "Quiet board").locator(".seg").count());
  await shot(page.locator("#rail"), "rail-expanded-prism");
  await page.reload();
  await page.locator("#decision-" + fixture.main.id).waitFor();
  assert.equal((await foldState(nav)).split(" ")[0], "on");
  await fold(nav).click();
  assert.equal(await foldState(nav), "off 2");

  // With the board menu open, one click on another board both closes it and switches.
  await row(nav, "Parked board").click();
  await page.getByRole("button", { name: "Board actions" }).click();
  await page.getByRole("menuitem", { name: "Remove board" }).waitFor();
  await mainRow.click();
  await page.locator(".lede h1", { hasText: "trial" }).waitFor();
  assert.equal(await page.getByRole("menuitem", { name: "Remove board" }).count(), 0);

  // Remove board asks first; cancel keeps it.
  await row(nav, "Parked board").click();
  let confirm = await removeBoard(page, "Parked board");
  await shot(page.locator(".lede"), "remove-confirm-prism");
  await confirm.getByRole("button", { name: "Cancel" }).click();
  assert.equal(await confirm.count(), 0);
  assert.ok(await row(nav, "Parked board").isVisible());
  confirm = await removeBoard(page, "Parked board");
  await confirm.getByRole("button", { name: "Archive board" }).click();
  await eventually(async () => assert.equal(await row(nav, "Parked board").count(), 0), "archived board stayed in the rail");
  assert.notEqual(await page.locator(".lede h1").textContent(), "Parked board");
  assert.equal(await archived(nav).locator("summary").textContent(), "Archived boards (1)");
  assert.equal(await foldState(nav), "off 2", "archived boards are not counted as empty");
  await archived(nav).locator("summary").click();
  assert.equal(await archived(nav).locator("li .row-name").textContent(), "Parked board");
  await shot(page.locator("#rail"), "rail-archived-prism");

  // Restore returns it to its place.
  await archived(nav).getByRole("button", { name: "Restore Parked board" }).click();
  await eventually(async () => assert.ok(await row(nav, "Parked board").isVisible()), "restored board missing");
  assert.equal(await archived(nav).count(), 0);
  const restored = await railNames(nav);
  assert.ok(restored.indexOf("Parked board") < restored.indexOf("Team"), `restored order ${restored}`);

  // Host boards keep their lifecycle unless the host opts in.
  await row(nav, "Hosted").click();
  await page.locator(".lede h1", { hasText: "Hosted" }).waitFor();
  assert.equal(await page.getByRole("button", { name: "Board actions" }).count(), 0);

  // A post brings an archived board back.
  await fold(nav).click();
  await row(nav, "Quiet board").click();
  confirm = await removeBoard(page, "Quiet board");
  await confirm.getByRole("button", { name: "Archive board" }).click();
  await eventually(async () => assert.equal(await archived(nav).locator("summary").textContent(), "Archived boards (1)"), "quiet board not archived");
  const posted = await page.request.post(`${fixture.origin}/api/v1/boards/${fixture.quiet.id}/items`, {
    headers: { Authorization: "Bearer " + fixture.admin },
    data: { kind: "fyi", subject: "Back on the rail" },
  });
  assert.equal(posted.status(), 201);
  const back = await posted.json();
  await eventually(async () => {
    assert.equal(await row(nav, "Quiet board").locator(".seg.fyi").textContent(), "1");
    assert.equal(await archived(nav).count(), 0);
  }, "posting did not bring the board back");

  // A response queued on a board is set aside while it is archived and returns with it.
  await row(nav, "Quiet board").click();
  await page.getByRole("tab", { name: /^FYIs,/ }).click();
  await page.locator("#decision-" + back.id).getByRole("button", { name: "Dismiss", exact: true }).click();
  assert.match(await tally.textContent(), /^1 queued/);
  await page.locator("body:not([data-answering])").waitFor();
  confirm = await removeBoard(page, "Quiet board");
  await confirm.getByRole("button", { name: "Archive board" }).click();
  await eventually(async () => assert.equal(await row(nav, "Quiet board").count(), 0), "quiet board stayed");
  assert.match(await tally.textContent(), /^0 queued/);
  assert.equal(await dots(nav).count(), 0);
  if (!await archived(nav).evaluate(node => node.open)) await archived(nav).locator("summary").click();
  await archived(nav).getByRole("button", { name: "Restore Quiet board" }).click();
  await eventually(async () => assert.match(await tally.textContent(), /^1 queued/), "queued response lost on archive");
  await page.reload();
  await page.locator("#decision-" + fixture.main.id).waitFor();
  assert.match(await tally.textContent(), /^1 queued/, "queued response survives a reload");
  await fold(nav).click();
  await context.close();
}

async function selectedEmpty(browser) {
  const context = await browser.newContext({ viewport: desktopSize, reducedMotion: "reduce" });
  const page = await context.newPage();
  page.on("pageerror", error => console.error(error));
  page.setDefaultTimeout(8000);
  // The closing board has no open items now; selecting it keeps it in the rail.
  await page.goto(fixture.selectedLaunch.replace(/board=\d+/, "board=" + fixture.closing.id));
  const nav = page.locator("#desktop-nav");
  await page.locator(".lede h1", { hasText: "Closing board" }).waitFor();
  const selected = row(nav, "Closing board");
  assert.equal(await selected.getAttribute("aria-current"), "true");
  assert.equal(await fold(nav).count(), 0, "the selected board is not counted as hidden");
  await context.close();
}

async function archivedTarget(browser) {
  // A link to an archived board says so and points at the archived list.
  const admin = await browser.newContext();
  const archivedResponse = await admin.request.post(`${fixture.origin}/api/v1/boards/${fixture.parked.id}/archive`, { headers: { Authorization: "Bearer " + fixture.admin } });
  assert.equal(archivedResponse.status(), 200);
  await admin.close();
  const context = await browser.newContext({ viewport: desktopSize, reducedMotion: "reduce" });
  const page = await context.newPage();
  page.on("pageerror", error => console.error(error));
  page.setDefaultTimeout(8000);
  await page.goto(fixture.archivedLaunch);
  const nav = page.locator("#desktop-nav");
  await page.locator("#status", { hasText: "Parked board is archived. Restore it from Archived boards to review it." }).waitFor();
  assert.ok(await archived(nav).evaluate(node => node.open), "archived list opens");
  assert.notEqual(await page.locator(".lede h1").textContent(), "Parked board");
  await archived(nav).getByRole("button", { name: "Restore Parked board" }).click();
  await eventually(async () => assert.ok(await row(nav, "Parked board").isVisible()), "restored from the link");
  await context.close();
}

async function phone(browser) {
  const context = await browser.newContext({ viewport: phoneSize, isMobile: true, hasTouch: true, reducedMotion: "reduce" });
  const page = await context.newPage();
  page.on("pageerror", error => console.error(error));
  page.setDefaultTimeout(8000);
  await page.goto(fixture.phoneLaunch);
  await page.locator("#decision-" + fixture.main.id).waitFor();
  const drawer = page.locator("#phone-nav");
  await page.locator("#drawer-trigger").tap();
  await fold(drawer).waitFor();
  assert.equal(await foldState(drawer), "off 1");
  await fold(drawer).tap();
  assert.equal((await foldState(drawer)).split(" ")[0], "on");
  assert.ok(await page.locator("#drawer").evaluate(node => node.open), "drawer stays open");
  assert.ok(await row(drawer, "Closing board").isVisible());
  await row(drawer, "Parked board").tap();
  await page.locator(".lede h1", { hasText: "Parked board" }).waitFor();
  const confirm = await removeBoard(page, "Parked board");
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "confirm fits the phone width");
  await confirm.getByRole("button", { name: "Archive board" }).tap();
  await page.locator("#drawer-trigger").tap();
  await eventually(async () => assert.equal(await archived(drawer).locator("summary").textContent(), "Archived boards (1)"), "drawer archive list");
  await archived(drawer).locator("summary").tap();
  await archived(drawer).getByRole("button", { name: "Restore Parked board" }).tap();
  await eventually(async () => assert.ok(await row(drawer, "Parked board").isVisible()), "restored in drawer");
  await fold(drawer).tap();
  await context.close();
}

async function themes(browser) {
  if (!fixture.screenshots) return;
  const context = await browser.newContext({ viewport: desktopSize, reducedMotion: "reduce" });
  const page = await context.newPage();
  await page.goto(fixture.themeLaunch);
  await page.locator("#decision-" + fixture.main.id).waitFor();
  await page.evaluate(() => { document.documentElement.dataset.theme = "sparse"; });
  const nav = page.locator("#desktop-nav");
  await shot(page.locator("#rail"), "rail-collapsed-sparse");
  await fold(nav).click();
  await shot(page.locator("#rail"), "rail-expanded-sparse");
  await row(nav, "Parked board").click();
  await page.getByRole("button", { name: "Board actions" }).click();
  await shot(page.locator(".lede"), "board-menu-sparse");
  await page.getByRole("button", { name: "Board actions" }).click();
  const confirm = await removeBoard(page, "Parked board");
  await shot(page.locator(".lede"), "remove-confirm-sparse");
  await confirm.getByRole("button", { name: "Archive board" }).click();
  await eventually(async () => assert.equal(await archived(nav).count(), 1), "theme archive");
  await archived(nav).locator("summary").click();
  await shot(page.locator("#rail"), "rail-archived-sparse");
  await archived(nav).getByRole("button", { name: "Restore Parked board" }).click();
  await eventually(async () => assert.equal(await archived(nav).count(), 0), "theme restore");
  await fold(nav).click();
  await context.close();
}

async function main() {
  const browser = await chromium.launch({ executablePath: fixture.executablePath || undefined, timeout: 10_000 });
  try {
    await desktop(browser);
    await selectedEmpty(browser);
    await archivedTarget(browser);
    await phone(browser);
    await themes(browser);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
