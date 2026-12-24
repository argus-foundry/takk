const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium, webkit } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const phone = fixture.width === "phone";
const nav = phone ? "#phone-nav" : "#desktop-nav";
const THEMES = ["prism", "ink", "bookish", "sparse", "springtime", "terminal", "afterglow", "brassworks"];

async function shot(page, name) {
  if (!fixture.screenshots) return;
  fs.mkdirSync(fixture.screenshots, { recursive: true });
  const file = `blocking-${fixture.browser}-${fixture.width}-${name}.png`;
  await page.screenshot({ path: path.join(fixture.screenshots, file), animations: "disabled" });
}

async function until(page, read, want, label) {
  const deadline = Date.now() + 8000;
  let got;
  do {
    got = await read().catch(error => error.message);
    if (JSON.stringify(got) === JSON.stringify(want)) return;
    await page.waitForTimeout(50);
  } while (Date.now() < deadline);
  assert.deepEqual(got, want, label);
}

// What the board list says about each board, in both copies of it.
const rowMarks = (page, list) => page.evaluate(([list, ids]) => ids.map(id => {
  const row = document.querySelector(`${list} .rail-row[data-role="${id}"]`);
  const mark = row?.querySelector(".row-blocking");
  if (!row) return "no row";
  const spoken = row.getAttribute("aria-label").match(/(\d+) blocking/)?.[1] || "";
  return `${mark ? mark.textContent : ""}|${spoken}|${mark?.querySelector("svg") ? "icon" : ""}`;
}), [list, [fixture.calm, fixture.stuck, fixture.custom]]);
const marked = n => n ? `${n}|${n}|icon` : "||";
async function expectRows(page, calm, stuck, custom) {
  const want = [marked(calm), marked(stuck), marked(custom)];
  await until(page, () => rowMarks(page, "#desktop-nav"), want, "desktop board list");
  assert.deepEqual(await rowMarks(page, "#phone-nav"), want, "phone board list");
}

const jump = page => page.locator(".blocking-jump");
async function expectHeader(page, n) {
  // Read in one step: a live update can remove a marker at any moment, and innerText would wait for it.
  await until(page, async () => (await jump(page).allInnerTexts()).join().trim(), n ? `${n} blocking` : "", "header");
  if (!n) return;
  assert.equal(await page.getByRole("button", { name: `${n} blocking`, exact: true }).count(), 1, "header accessible name");
}

const tabMarks = page => page.locator("[data-tab]").evaluateAll(tabs => Object.fromEntries(tabs
  .filter(tab => !tab.querySelector(".tab-blocking").hidden)
  .map(tab => [tab.dataset.tab, tab.getAttribute("aria-label").match(/\d+ blocking/)?.[0] || ""])));

async function expectPicker(page, n) {
  const trigger = page.locator("#drawer-trigger");
  if (!phone) return assert.equal(await trigger.isVisible(), false);
  await until(page, async () => (await trigger.locator(".trigger-blocking").allInnerTexts()).join().trim(), n ? `${n} blocking elsewhere` : "", "board picker");
  const name = await trigger.getAttribute("aria-label");
  if (n) assert.match(name, new RegExp(`, ${n} blocking on other boards$`));
  else assert.equal(name, null);
}

async function visit(page, id) {
  await page.locator("body:not([data-answering])").waitFor();
  if (phone) await page.locator("#drawer-trigger").click();
  await page.locator(`${nav} .rail-row[data-role="${id}"]`).click();
  await page.locator(`#desktop-nav .rail-row[data-role="${id}"][aria-current="true"]`).waitFor({ state: "attached" });
}

async function submit(page) {
  await page.locator("body:not([data-answering])").waitFor();
  const response = page.waitForResponse(r => r.url().endsWith("/responses"));
  await page.keyboard.press("Control+Enter");
  assert.equal((await response).status(), 200);
  await page.locator("#tally").getByText(/^0 queued/).waitFor({ state: "attached" });
  await page.locator("body:not([data-answering])").waitFor();
}

const api = (page, method, url, token, data) => page.request.fetch(new URL("/api/v1" + url, fixture.launch).href,
  { method, headers: { Authorization: "Bearer " + token }, data });
async function post(page, board, subject, blocking = true) {
  const response = await api(page, "POST", `/boards/${board}/items`, fixture.admin, { kind: "action", subject, fields: { blocking } });
  assert.equal(response.status(), 201, await response.text());
  return response.json();
}
// An agent changes whether an existing action is blocking.
async function setBlocking(page, item, blocking) {
  const current = await (await api(page, "GET", `/items/${item}`, fixture.admin)).json();
  const response = await api(page, "PATCH", `/items/${item}`, fixture.admin, { expected_revision: current.revision, fields: { blocking } });
  assert.equal(response.status(), 200, await response.text());
}
const scroller = phone ? "#board-scroll" : "#board-scroll .board-column";
const top = async locator => (await locator.boundingBox()).y;
const held = async (locator, before, what) => assert.ok(Math.abs(await top(locator) - before) <= 2, `${what} moved from ${before} to ${await top(locator)}`);

// Closes an item from outside the page.
async function resolve(page, board, item) {
  const current = await (await api(page, "GET", `/items/${item}`, fixture.human)).json();
  const response = await api(page, "POST", `/boards/${board}/responses`, fixture.human,
    { actions: [{ action_id: "outside-" + item, item_id: item, expected_revision: current.revision, action: "done" }] });
  assert.equal(response.status(), 200, await response.text());
}

const card = (page, id) => page.locator(`#decision-${id}`);
const cardIDs = page => page.locator("#main section.decision[id]").evaluateAll(nodes => nodes.map(n => Number(n.id.slice(9))));

// Every marker on screen, in each built-in theme: text against its own fill, and no looping motion.
async function checkThemes(page) {
  const first = await page.evaluate(() => document.documentElement.dataset.theme);
  for (const theme of THEMES) {
    const problems = await page.evaluate(theme => {
      document.documentElement.dataset.theme = theme;
      const channels = value => value.match(/[\d.]+/g).map(Number);
      const luminance = ([r, g, b]) => [r, g, b].map(c => c / 255)
        .map(c => c <= .04045 ? c / 12.92 : ((c + .055) / 1.055) ** 2.4)
        .reduce((sum, c, i) => sum + c * [.2126, .7152, .0722][i], 0);
      const marks = [...document.querySelectorAll(".blocking-mark")].filter(n => n.getClientRects().length);
      const problems = marks.length ? [] : ["no visible marker"];
      for (const mark of marks) {
        const style = getComputedStyle(mark);
        const [text, fill] = [channels(style.color), channels(style.backgroundColor)];
        const [light, dark] = [luminance(text), luminance(fill)].sort((a, b) => b - a);
        const ratio = (light + .05) / (dark + .05);
        if (fill[3] === 0 || !(ratio >= 4.5)) problems.push(`${mark.className}: ${style.color} on ${style.backgroundColor}`);
        if (mark.getAnimations({ subtree: true }).some(a => a.effect.getTiming().iterations === Infinity)) problems.push("loops");
      }
      return problems;
    }, theme);
    assert.deepEqual(problems, [], theme);
  }
  await page.evaluate(theme => { document.documentElement.dataset.theme = theme; }, first);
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
    page.on("pageerror", error => error.message.includes("due to access control checks") || errors.push(error.message));
    await page.goto(fixture.launch);

    // A calm board is selected: only the other boards are marked, and it shows nothing.
    await page.locator(`#desktop-nav .rail-row[data-role="${fixture.calm}"][aria-current="true"]`).waitFor({ state: "attached" });
    await expectRows(page, 0, 2, 1);
    await expectHeader(page, 0);
    assert.deepEqual(await tabMarks(page), {});
    await expectPicker(page, 3);
    await shot(page, "blocked-not-selected");
    if (phone) {
      await page.locator("#drawer-trigger").click();
      await shot(page, "drawer");
      await checkThemes(page);
      await page.locator("#drawer-close").click();
    }

    // The header says how many, and goes there from another tab.
    await visit(page, fixture.stuck);
    await expectHeader(page, 2);
    await expectPicker(page, 1);
    assert.deepEqual(await tabMarks(page), { action: "2 blocking" });
    assert.equal(await page.locator('[data-tab="decision"]').getAttribute("aria-selected"), "true");
    await shot(page, "selected-header");
    await jump(page).click();
    await page.locator('[data-tab="action"][aria-selected="true"]').waitFor();
    await until(page, () => page.evaluate(() => document.activeElement?.id), `decision-${fixture.blockers[0]}`, "focus");
    assert.deepEqual(await cardIDs(page), [...fixture.blockers, ...fixture.plain]);
    await shot(page, "first-blocker");
    await checkThemes(page);
    if (fixture.screenshots) {
      await page.evaluate(() => { document.documentElement.dataset.theme = "springtime"; });
      await shot(page, "light-theme");
      await page.evaluate(() => { document.documentElement.dataset.theme = "prism"; });
    }

    // An arrival goes above the ordinary actions without moving the card being written on.
    const writing = card(page, fixture.plain[0]).locator("textarea");
    await writing.scrollIntoViewIfNeeded();
    await writing.fill("half a thought");
    const before = (await writing.boundingBox()).y;
    const arrived = await post(page, fixture.stuck, "Sign the certificate");
    await expectHeader(page, 3);
    await expectRows(page, 0, 3, 1);
    assert.deepEqual(await cardIDs(page), [...fixture.blockers, arrived.id, ...fixture.plain]);
    assert.ok(Math.abs((await writing.boundingBox()).y - before) <= 2, "the card being written on moved");
    assert.equal(await writing.evaluate(n => n === document.activeElement && n.value), "half a thought");
    await resolve(page, fixture.stuck, arrived.id);
    await expectHeader(page, 2);
    await expectRows(page, 0, 2, 1);
    // So does an existing action that becomes blocking.
    const last = fixture.plain[fixture.plain.length - 1];
    let at = await top(writing);
    await setBlocking(page, last, true);
    await expectHeader(page, 3);
    await held(writing, at, "the card being written on");
    await setBlocking(page, last, false);
    await expectHeader(page, 2);
    await writing.fill("");

    // And the card being written on, when it is the one that becomes blocking.
    const own = card(page, last).locator("textarea");
    await own.scrollIntoViewIfNeeded();
    await own.fill("mid sentence");
    await setBlocking(page, last, true);
    await expectHeader(page, 3);
    // The edit opens its comparison above the textarea, so it may shift, but it stays on screen.
    const box = await own.boundingBox();
    assert.ok(box.y >= 0 && box.y + box.height <= page.viewportSize().height, `its own textarea left the screen: ${box.y}`);
    assert.equal(await own.evaluate(n => n === document.activeElement && n.value), "mid sentence");
    await setBlocking(page, last, false);
    await expectHeader(page, 2);
    await own.fill("");
    await own.blur();

    // A reader who only scrolled keeps the card in view, not the keyboard-selected one.
    const reading = card(page, fixture.plain[1]);
    // The keyboard-selected card is a blocker, above where the new one will land.
    await card(page, fixture.blockers[0]).locator("h2").click();
    await page.evaluate(() => document.activeElement?.blur());
    await page.locator(scroller).evaluate((node, id) => {
      const target = document.getElementById("decision-" + id);
      node.scrollTop += target.getBoundingClientRect().top - node.getBoundingClientRect().top - 90;
    }, fixture.plain[1]);
    at = await top(reading);
    const second = await post(page, fixture.stuck, "Renew the licence");
    await expectHeader(page, 3);
    await held(reading, at, "the card being read");
    await resolve(page, fixture.stuck, second.id);
    await expectHeader(page, 2);

    // Scrolled only a little, with the counts in view, a new blocker does not push them away.
    await page.locator(scroller).evaluate(node => { node.scrollTop = 20; });
    const counts = page.locator(".stat-row");
    at = await top(counts);
    const third = await post(page, fixture.stuck, "Sign the lease");
    await expectHeader(page, 3);
    await held(counts, at, "the counts");
    await resolve(page, fixture.stuck, third.id);
    await expectHeader(page, 2);

    // The header button keeps the keyboard focus through a live update elsewhere.
    await jump(page).focus();
    await post(page, fixture.calm, "Water the plants", false);
    await until(page, () => page.locator(`#desktop-nav .rail-row[data-role="${fixture.calm}"]`).getAttribute("aria-label").then(label => /2 actions/.test(label)), true, "arrival elsewhere");
    assert.equal(await jump(page).evaluate(n => n === document.activeElement), true, "header button focus");
    await jump(page).blur();

    // Deferred blockers do not count, even while shown.
    await card(page, fixture.blockers[1]).locator("h2").click();
    await card(page, fixture.blockers[1]).locator('[data-act="defer"]').click();
    await expectHeader(page, 1);
    await page.keyboard.press("d");
    await page.locator('.btn[data-act="deferred"][aria-pressed="true"]').waitFor({ state: "attached" });
    await expectHeader(page, 1);
    await card(page, fixture.blockers[1]).locator('[data-act="defer"]').click();
    await expectHeader(page, 2);
    await page.keyboard.press("d");

    // A queued closing response leaves the count at once.
    await card(page, fixture.blockers[0]).locator("h2").click();
    await card(page, fixture.blockers[0]).locator('[data-response="done"]').click();
    await expectHeader(page, 1);
    await expectRows(page, 0, 1, 1);
    await submit(page);
    await expectHeader(page, 1);
    await card(page, fixture.blockers[1]).locator("h2").click();
    await card(page, fixture.blockers[1]).locator('[data-response="send_back"]').click();
    await card(page, fixture.blockers[1]).locator("textarea").fill("The quote expired.");
    await expectHeader(page, 0);
    await expectRows(page, 0, 0, 1);
    assert.deepEqual(await tabMarks(page), {});
    await submit(page);
    await expectHeader(page, 0);
    await expectRows(page, 0, 0, 1);

    // A custom kind counts unless it is quiet, and its tab is marked.
    await visit(page, fixture.custom);
    await expectHeader(page, 1);
    await expectPicker(page, 0);
    assert.deepEqual(await tabMarks(page), { other: "1 blocking" });
    await jump(page).click();
    await page.locator('[data-tab="other"][aria-selected="true"]').waitFor();
    // The quiet note is older but is no blocker, so it does not lead.
    assert.deepEqual(await cardIDs(page), [fixture.check, fixture.note]);
    await until(page, () => page.evaluate(() => document.activeElement?.id), `decision-${fixture.check}`, "focus");
    await resolve(page, fixture.custom, fixture.check);

    // No blockers anywhere: nothing is shown at all.
    await expectHeader(page, 0);
    await expectRows(page, 0, 0, 0);
    await expectPicker(page, 0);
    assert.equal(await page.locator(".blocking-mark:visible").count(), 0);
    assert.deepEqual(await tabMarks(page), {});
    await shot(page, "zero");

    // A blocker on another board reaches the list and the picker live.
    await post(page, fixture.calm, "Unlock the account");
    await expectRows(page, 1, 0, 0);
    await expectPicker(page, 1);
    await expectHeader(page, 0);
    await shot(page, "live-elsewhere");

    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exit(1); });
