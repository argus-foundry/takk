const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium, webkit } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const phone = fixture.width === "phone";

async function shot(page, name) {
  if (!fixture.screenshots) return;
  fs.mkdirSync(fixture.screenshots, { recursive: true });
  const file = `items-left-${fixture.browser}-${fixture.width}-${name}.png`;
  await page.screenshot({ path: path.join(fixture.screenshots, file), animations: "disabled" });
}

const hero = page => page.locator(".hero-stat");
// The visible number and the spoken label, without the animation's outgoing copy.
const heroText = page => hero(page).evaluate(node => {
  const [count, label] = node.children;
  return `${count.querySelector(".roll-value").textContent} ${label.textContent} | ${node.getAttribute("aria-label")}`;
});
const left = (count, queued = 0) => {
  const items = count === 1 ? "item" : "items";
  return `${count} ${items} left | ${count} ${items} left, ${queued} queued`;
};
async function expectLeft(page, count, queued) {
  const want = left(count, queued);
  const deadline = Date.now() + 8000;
  while (await heroText(page).catch(() => "") !== want && Date.now() < deadline) await page.waitForTimeout(50);
  assert.equal(await heroText(page), want);
}
const tabCounts = page => page.locator("[data-tab]").evaluateAll(tabs =>
  Object.fromEntries(tabs.map(tab => [tab.dataset.tab, tab.querySelector(".count-badge").textContent])));

async function visit(page, id) {
  // Board changes wait while a chosen answer is still settling.
  await page.locator("body:not([data-answering])").waitFor();
  if (phone) await page.locator("#drawer-trigger").click();
  await page.locator(`${phone ? "#phone-nav" : "#desktop-nav"} .rail-row[data-role="${id}"]`).click();
  await page.locator(`#desktop-nav .rail-row[data-role="${id}"][aria-current="true"]`).waitFor({ state: "attached", timeout: 3000 })
    .catch(async error => { await shot(page, "visit-failed"); throw error; });
}

async function submit(page) {
  await page.locator("body:not([data-answering])").waitFor();
  const response = page.waitForResponse(r => r.url().endsWith("/responses"));
  await page.keyboard.press("Control+Enter");
  assert.equal((await response).status(), 200);
  await page.locator("#tally").getByText(/^0 queued/).waitFor({ state: "attached" });
  await page.locator("body:not([data-answering])").waitFor();
}

async function post(page, board, kind, subject) {
  const response = await page.request.post(new URL(`/api/v1/boards/${board}/items`, fixture.launch).href, {
    headers: { Authorization: "Bearer " + fixture.admin }, data: { kind, subject },
  });
  assert.equal(response.status(), 201, await response.text());
}

async function main() {
  const browser = fixture.browser === "webkit"
    ? await webkit.launch()
    : await chromium.launch({ executablePath: fixture.executablePath || undefined });
  try {
    const page = await browser.newPage(phone
      ? { viewport: { width: 390, height: 844 }, hasTouch: true, reducedMotion: "reduce" }
      : { viewport: { width: 1280, height: 900 }, reducedMotion: "reduce" });
    page.setDefaultTimeout(8000);
    const errors = [];
    // WebKit reports a request that a reload cancelled as a page error.
    page.on("pageerror", error => error.message.includes("due to access control checks") || errors.push(error.message));
    await page.goto(fixture.launch);

    // Decide opens on the board that has something waiting, not the todos-only one above it.
    await expectLeft(page, 28);
    const rail = page.locator(`#desktop-nav .rail-row[data-role="${fixture.reported}"]`);
    assert.equal(await rail.getAttribute("aria-current"), "true");
    assert.deepEqual(await tabCounts(page), { decision: "7", fyi: "6", action: "15", todo: "3", task: "49" });
    assert.match(await rail.getAttribute("aria-label"), /7 decisions, 6 FYIs, 15 actions, 3 todos, 49 tasks/);
    await shot(page, "reported-board");

    // Deferred items are never counted, even while they are shown.
    await page.locator('[data-tab="action"]').click();
    await page.locator('[data-act="defer"]').first().click();
    await expectLeft(page, 27);
    await page.keyboard.press("d");
    await page.locator('.btn[data-act="deferred"][aria-pressed="true"]').waitFor({ state: "attached" });
    await expectLeft(page, 27);
    assert.equal((await tabCounts(page)).action, "15");
    await page.locator('[data-act="defer"]', { hasText: "Restore" }).click();
    await expectLeft(page, 28);
    await page.keyboard.press("d");

    // A queued closing response leaves the number at once.
    await page.locator('[data-response="done"]').first().click();
    await expectLeft(page, 27, 1);

    // Once sent, a done action stays out, and so does one sent back.
    await submit(page);
    await expectLeft(page, 27);
    const card = page.locator("section.decision:has([data-response=send_back])").first();
    await card.locator('[data-response="send_back"]').click();
    await card.locator("textarea").fill("The quote expired.");
    await expectLeft(page, 26, 1);
    await submit(page);
    await expectLeft(page, 26);

    // Only todos and tasks: nothing is waiting, and both tabs stay reachable.
    await visit(page, fixture.parked);
    await expectLeft(page, 0);
    assert.deepEqual(await tabCounts(page), { decision: "0", fyi: "0", action: "0", todo: "2", task: "3" });
    await page.locator('[data-tab="decision"]').click();
    await page.locator(".empty-state").getByText("This board has nothing waiting on you.").locator("visible=true").waitFor();
    await shot(page, "todos-and-tasks-only");
    await page.locator('[data-tab="todo"]').click();
    assert.equal(await page.locator("section.decision:not(.empty-state)").count(), 2);
    await page.locator('[data-tab="task"]').click();
    await page.getByText("host/task 1", { exact: true }).waitFor();

    // Live arrivals: a todo leaves the number alone, a decision raises it.
    await post(page, fixture.parked, "todo", "Another todo");
    await page.locator('[data-tab="todo"] .count-badge', { hasText: "3" }).waitFor();
    await expectLeft(page, 0);
    await post(page, fixture.parked, "decision", "Choose a rollout");
    await expectLeft(page, 1);
    await shot(page, "one-item-left");
    await post(page, fixture.parked, "decision", "Choose a region");
    await expectLeft(page, 2);

    // A normal custom kind counts and a quiet one does not. Both are under Other.
    await visit(page, fixture.custom);
    await expectLeft(page, 1);
    assert.equal((await tabCounts(page)).other, "2");

    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exit(1); });
