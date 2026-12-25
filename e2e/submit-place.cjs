const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium, webkit } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const phone = fixture.width === "phone";
const auth = { Authorization: "Bearer " + fixture.admin };
const card = (view, item) => view.locator("#decision-" + item.id);
const toast = view => view.locator(".toast");
const settled = view => view.locator("body:not([data-answering])").waitFor();
const top = locator => locator.evaluate(node => node.getBoundingClientRect().top);
const scroller = "(matchMedia('(max-width: 850px)').matches ? document.querySelector('#board-scroll') : document.querySelector('.board-column'))";
const scrolled = view => view.locator("body").evaluate((_, s) => eval(s).scrollTop, scroller);

async function shot(page, name) {
  if (fixture.screenshots) await page.screenshot({ path: `${fixture.screenshots}/submit-place-${fixture.browser}-${fixture.width}-${name}.png` });
}

async function press(locator) {
  if (phone) await locator.tap();
  else await locator.click();
}

async function answer(view, item) {
  await press(card(view, item).locator('.opt[data-choice="1"]'));
  await card(view, item).locator(".fold-check").waitFor();
  await settled(view);
}

// Make the card active without answering it, then put its top at y.
async function hold(view, item, y) {
  await settled(view);
  if (!await card(view, item).evaluate(n => n.classList.contains("kb-active"))) await press(card(view, item).locator("h2, .fold-subject"));
  await card(view, item).and(view.locator(".kb-active")).waitFor();
  await card(view, item).evaluate((node, { s, y }) => {
    eval(s).scrollBy({ top: node.getBoundingClientRect().top - y, behavior: "instant" });
  }, { s: scroller, y });
}

async function send(view, how = "pointer") {
  await settled(view);
  const response = view.waitForResponse(r => r.url().endsWith("/responses"));
  if (how === "keyboard") await view.keyboard.press("Control+Enter");
  else await press(view.locator("#submit"));
  await response;
  await toast(view).waitFor();
}

async function held(view, item, before, what) {
  const after = await top(card(view, item));
  assert(Math.abs(after - before) <= 2, `${what}: card moved from ${before} to ${after}`);
  assert(await card(view, item).evaluate(n => n.classList.contains("kb-active")), `${what}: card is no longer active`);
  assert(await card(view, item).evaluate(n => n.contains(document.activeElement)), `${what}: focus left the card`);
}

async function inView(view, item, what) {
  const box = await card(view, item).evaluate(node => {
    const r = node.getBoundingClientRect();
    return { top: r.top, bottom: r.bottom, limit: document.querySelector("#queue").getBoundingClientRect().top, head: document.querySelector(".bar").getBoundingClientRect().bottom };
  });
  assert(box.top >= box.head - 1 && box.top < box.limit - 40, `${what}: card not in view ${JSON.stringify(box)}`);
}

// The toast covers neither the queue bar nor a control of the active card. It
// moves on the next frame after a scroll, so allow it a moment to settle.
async function clear(view, what) {
  const measure = () => view.locator("body").evaluate(() => {
    const t = document.querySelector(".toast").getBoundingClientRect();
    const hit = r => r.width && r.height && r.left < t.right && r.right > t.left && r.top < t.bottom && r.bottom > t.top;
    const nodes = [document.querySelector("#queue"), ...document.querySelectorAll(".decision.kb-active button, .decision.kb-active textarea")];
    return nodes.filter(n => hit(n.getBoundingClientRect())).map(n => n.id || n.className || n.textContent);
  });
  let covered = await measure();
  for (let tries = 0; covered.length && tries < 10; tries++) {
    await new Promise(resolve => setTimeout(resolve, 100));
    covered = await measure();
  }
  assert.deepEqual(covered, [], `${what}: the toast covers ${covered}`);
  const box = await view.locator(".toast").boundingBox(), size = view.viewportSize();
  assert(box.x >= 0 && box.y >= 0 && box.x + box.width <= size.width && box.y + box.height <= size.height, `${what}: toast off screen ${JSON.stringify(box)}`);
}

const scenarios = {
  async above(page, items) {
    for (const item of items.slice(0, 3)) await answer(page, item);
    await hold(page, items[3], 320);
    const before = await top(card(page, items[3]));
    await send(page);
    await card(page, items[0]).waitFor({ state: "detached" });
    await held(page, items[3], before, "answered cards above");
    assert.match(await toast(page).textContent(), /Answers sent/);
    await clear(page, "success");
    assert.equal(await toast(page).evaluate(n => n.contains(document.activeElement)), false, "the toast took focus");
    await shot(page, "toast");
  },
  async below(page, items) {
    for (const item of items.slice(4, 7)) await answer(page, item);
    await hold(page, items[2], 260);
    const before = await top(card(page, items[2]));
    await send(page, "keyboard");
    await card(page, items[4]).waitFor({ state: "detached" });
    await held(page, items[2], before, "answered cards below");
  },
  async submitted(page, items) {
    for (const item of items.slice(0, 3)) await answer(page, item);
    await hold(page, items[2], 260);
    await send(page);
    await card(page, items[2]).waitFor({ state: "detached" });
    await card(page, items[3]).and(page.locator(".kb-active")).waitFor();
    assert(await card(page, items[3]).evaluate(n => n.contains(document.activeElement)), "focus did not move to the next card");
    await inView(page, items[3], "next unanswered");
    assert(await scrolled(page) > 0, "jumped to the top");
  },
  async previous(page, items) {
    await answer(page, items[4]);
    await answer(page, items[5]);
    await hold(page, items[5], 300);
    await send(page);
    await card(page, items[5]).waitFor({ state: "detached" });
    await card(page, items[3]).and(page.locator(".kb-active")).waitFor();
    await inView(page, items[3], "nearest before");
    assert(await scrolled(page) > 0, "jumped to the top");
  },
  async last(page, items) {
    for (const item of items.slice(0, 7)) await answer(page, item);
    await hold(page, items[7], 200);
    await send(page);
    await card(page, items[0]).waitFor({ state: "detached" });
    // The list is now too short to hold the position: the closest possible one.
    await card(page, items[7]).and(page.locator(".kb-active")).waitFor();
    await inView(page, items[7], "last item");
  },
  async empty(page, items) {
    for (const item of items) await answer(page, item);
    await send(page);
    await page.locator(".empty-state").waitFor();
    assert.match(await toast(page).textContent(), /Answers sent/);
    await page.getByRole("status").filter({ hasText: "Answers sent" }).waitFor({ state: "attached" });
  },
  async live(page, items, name) {
    for (const item of items.slice(0, 3)) await answer(page, item);
    await hold(page, items[5], 300);
    let release;
    const gate = new Promise(resolve => { release = resolve; });
    await page.route("**/responses", async route => { const response = await route.fetch(); await gate; await route.fulfill({ response }); });
    await press(page.locator("#submit"));
    await page.locator("#submit .label").getByText("Sending…").waitFor();
    const posted = await page.request.post(`${fixture.origin}/api/v1/boards/${fixture.boards[name]}/items`, { headers: auth, data: fixture.extra });
    assert.equal(posted.status(), 201);
    // The agent also grows a card above the active one.
    const grown = await page.request.patch(`${fixture.origin}/api/v1/items/${items[3].id}`, { headers: auth, data: { expected_revision: items[3].revision, body: "Longer now.\n\n".repeat(8) } });
    assert.equal(grown.status(), 200);
    // Scrolling while the answers are in flight is the reader's choice to keep.
    await card(page, items[5]).evaluate((node, s) => eval(s).scrollBy({ top: 40, behavior: "instant" }), scroller);
    const before = await top(card(page, items[5]));
    release();
    await toast(page).waitFor();
    await page.getByRole("heading", { name: "Arrived during submit" }).waitFor();
    await card(page, items[0]).waitFor({ state: "detached" });
    await held(page, items[5], before, "live update during submit");
  },
  async typing(page, items) {
    for (const item of items.slice(0, 3)) await answer(page, item);
    await hold(page, items[4], 200);
    const note = page.locator("#note-" + items[4].id);
    await note.fill("half a thought");
    await note.evaluate(n => n.setSelectionRange(4, 4));
    const before = await top(card(page, items[4]));
    const response = page.waitForResponse(r => r.url().endsWith("/responses"));
    await note.press("Control+Enter");
    await response;
    await toast(page).waitFor();
    await card(page, items[0]).waitFor({ state: "detached" });
    await held(page, items[4], before, "typing a note");
    assert.deepEqual(await note.evaluate(n => [n.value, n.selectionStart, n === document.activeElement]), ["half a thought", 4, true]);
  },
  async review(page, items) {
    for (const item of items.slice(0, 3)) await answer(page, item);
    await hold(page, items[5], 260);
    const before = await top(card(page, items[5]));
    if (phone) {
      await press(page.locator("#queue-more"));
      await press(page.locator("#review"));
    } else await page.keyboard.press("v");
    await page.getByRole("heading", { name: "Queued responses" }).waitFor();
    await send(page);
    await card(page, items[0]).waitFor({ state: "detached" });
    await held(page, items[5], before, "submit from Review queued");
  },
  async inflight(page, items) {
    await answer(page, items[0]);
    await hold(page, items[3], 200);
    const note = page.locator("#note-" + items[3].id);
    await note.fill("half");
    let release;
    const gate = new Promise(resolve => { release = resolve; });
    await page.route("**/responses", async route => { const response = await route.fetch(); await gate; await route.fulfill({ response }); });
    await note.press("Control+Enter");
    await page.locator("#submit .label").getByText("Sending…").waitFor();
    await page.keyboard.type(" a thought");
    assert.deepEqual(await note.evaluate(n => [n.value, n === document.activeElement]), ["half a thought", true], "typing while sending");
    release();
    await toast(page).waitFor();
    assert.deepEqual(await note.evaluate(n => [n.value, n.selectionStart, n === document.activeElement]), ["half a thought", 14, true]);
  },
  async requeued(page, items) {
    await answer(page, items[0]);
    // Reopen the queued card and keep writing in it while it is sent.
    await press(card(page, items[0]).locator(".fold-subject"));
    const note = page.locator("#note-" + items[0].id);
    await note.fill("with a note");
    let release;
    const gate = new Promise(resolve => { release = resolve; });
    await page.route("**/responses", async route => { const response = await route.fetch(); await gate; await route.fulfill({ response }); });
    await note.press("Control+Enter");
    await page.locator("#submit .label").getByText("Sending…").waitFor();
    await page.keyboard.type("/x");
    assert.deepEqual(await note.evaluate(n => [n.value, n.readOnly, n === document.activeElement]), ["with a note", true, true], "a note on its way");
    assert.equal(await page.locator("#search").evaluate(n => n.open), false, "typing reached the page shortcuts");
    release();
    await card(page, items[0]).waitFor({ state: "detached" });
  },
  async hover(page, items) {
    if (phone) return;
    await answer(page, items[0]);
    await hold(page, items[1], 300);
    await send(page);
    await toast(page).hover();
    await page.waitForTimeout(7000);
    assert.equal(await toast(page).count(), 1, "the toast left while hovered");
    await page.mouse.move(5, 5);
    await toast(page).waitFor({ state: "detached", timeout: 7500 });
  },
  async archived(page, items, name) {
    await answer(page, items[1]);
    await hold(page, items[3], 260);
    await page.route("**/responses", async route => {
      const body = route.request().postDataJSON();
      body.actions[0].expected_revision += 7;
      await route.continue({ postData: JSON.stringify(body) });
    });
    await send(page);
    await toast(page).getByRole("button", { name: "Show item" }).waitFor();
    const archived = await page.request.post(`${fixture.origin}/api/v1/boards/${fixture.boards[name]}/archive`, { headers: auth });
    assert(archived.ok(), "archive: " + await archived.text());
    // Nothing is left to show on a board that is gone.
    await toast(page).getByRole("button", { name: "Show item" }).waitFor({ state: "detached" });
  },
  async tall(page, items) {
    await answer(page, items[0]);
    await hold(page, items[1], 260);
    await send(page);
    // Put one of the card's controls in each place the toast would normally go.
    const where = await card(page, items[1]).evaluate(node => {
      const spots = [document.querySelector("#queue").getBoundingClientRect().top - 40, 30];
      return spots.map((y, index) => {
        const control = document.createElement("button");
        control.textContent = "probe " + index;
        control.style.cssText = `position:fixed;left:0;right:0;width:100%;height:30px;top:${y - 15}px`;
        node.append(control);
        return y;
      });
    });
    assert.equal(where.length, 2);
    await page.evaluate(() => dispatchEvent(new Event("resize")));
    await clear(page, "controls top and bottom");
  },
  // Blocking markers and the submit result share the page: blockers close, the
  // header count and the phone's picker lose them, and the reader stays put.
  async blockers(page, items, name) {
    const post = async (subject, blocking) => {
      const made = await page.request.post(`${fixture.origin}/api/v1/boards/${fixture.boards[name]}/items`, { headers: auth, data: { kind: "action", subject, body: "Approve the quote.", fields: { blocking } } });
      assert.equal(made.status(), 201);
      return made.json();
    };
    const first = await post("Sign the order", true), second = await post("Rotate the key", true);
    await answer(page, items[0]);
    const jump = page.getByRole("button", { name: "2 blocking", exact: true });
    await jump.waitFor();
    await press(jump);
    await card(page, first).and(page.locator(".kb-active")).waitFor();
    await press(card(page, first).locator('[data-response="done"]'));
    await card(page, first).locator(".fold-check").waitFor();
    await settled(page);
    await hold(page, second, 320);
    const before = await top(card(page, second));
    await send(page);
    await card(page, first).waitFor({ state: "detached" });
    await held(page, second, before, "submit beside a blocker");
    await page.getByRole("button", { name: "1 blocking", exact: true }).waitFor();
    await clear(page, "beside a blocker");
    // Jumping to the blocker is navigation, so a success leaves with it.
    await press(page.getByRole("tab", { name: /^Decisions/ }));
    await toast(page).waitFor({ state: "detached" });
    // A failure stays through the jump and covers none of the blocker's controls.
    await answer(page, items[1]);
    await page.route("**/responses", async route => {
      const body = route.request().postDataJSON();
      body.actions[0].expected_revision += 7;
      await route.continue({ postData: JSON.stringify(body) });
    });
    await send(page);
    await press(page.getByRole("button", { name: "1 blocking", exact: true }));
    await card(page, second).and(page.locator(".kb-active")).waitFor();
    assert.equal(await toast(page).count(), 1, "the failure left on the jump to a blocker");
    await clear(page, "after the jump to a blocker");
    await shot(page, "blocker");
  },
  async failure(page, items) {
    for (const item of [items[1], items[2], items[3]]) await answer(page, item);
    await hold(page, items[5], 260);
    // A stale revision makes the server refuse one of the three responses.
    await page.route("**/responses", async route => {
      const body = route.request().postDataJSON();
      body.actions.find(a => a.item_id === items[1].id).expected_revision += 7;
      await route.continue({ postData: JSON.stringify(body) });
    });
    const before = await top(card(page, items[5]));
    await send(page);
    await card(page, items[2]).waitFor({ state: "detached" });
    await held(page, items[5], before, "partial failure");
    assert.match(await toast(page).textContent(), /2 sent · 1 needs another look/);
    await clear(page, "failure");
    await shot(page, "partial-failure");
    await page.waitForTimeout(7500);
    assert.equal(await toast(page).count(), 1, "the failure toast timed out");
    await press(page.getByRole("tab", { name: /^FYIs/ }));
    assert.equal(await toast(page).count(), 1, "the failure toast left on navigation");
    await press(toast(page).getByRole("button", { name: "Show item" }));
    await card(page, items[1]).and(page.locator(".kb-active")).waitFor();
    assert(await card(page, items[1]).evaluate(n => n === document.activeElement), "the failed card is not focused");
    await inView(page, items[1], "go to failed item");
    assert.match(await card(page, items[1]).textContent(), /Item changed|another look|try again/i);
    await press(toast(page).getByRole("button", { name: "Dismiss" }));
    await toast(page).waitFor({ state: "detached" });
  },
  async refresh(page, items) {
    await answer(page, items[0]);
    await hold(page, items[3], 260);
    await page.route("**/responses", async route => {
      const response = await route.fetch();
      await page.route("**/api/v1/boards**", r => r.fulfill({ status: 500, contentType: "application/json", body: '{"error":"down"}' }));
      await route.fulfill({ response });
    });
    await send(page);
    assert.match(await toast(page).textContent(), /Board refresh failed/);
    await page.waitForTimeout(7000);
    assert.equal(await toast(page).count(), 1, "the refresh failure timed out");
    assert.equal(await page.locator("#status").textContent(), "", "the error is still in the page flow");
  },
  async toast(page, items) {
    await answer(page, items[0]);
    await hold(page, items[1], 300);
    await send(page);
    assert.equal(await toast(page).evaluate(n => getComputedStyle(n).position), "fixed");
    assert.equal(await toast(page).evaluate(n => getComputedStyle(n).animationName), "none", "reduced motion");
    // A second submit replaces the first toast.
    await answer(page, items[1]);
    await hold(page, items[2], 300);
    await send(page);
    assert.equal(await toast(page).count(), 1);
    // Dismissing it moves nothing.
    let before = await top(card(page, items[2]));
    await press(toast(page).getByRole("button", { name: "Dismiss" }));
    await toast(page).waitFor({ state: "detached" });
    assert.equal(await top(card(page, items[2])), before, "dismissing moved the page");
    // It waits while focused, then leaves by itself.
    await answer(page, items[2]);
    await hold(page, items[3], 300);
    await send(page);
    await toast(page).getByRole("button", { name: "Dismiss" }).focus();
    before = await top(card(page, items[3]));
    await page.waitForTimeout(7500);
    assert.equal(await toast(page).count(), 1, "the toast left while focused");
    await card(page, items[3]).evaluate(n => n.focus({ preventScroll: true }));
    await toast(page).waitFor({ state: "detached", timeout: 7500 });
    assert.equal(await top(card(page, items[3])), before, "the toast leaving moved the page");
  },
  async framed(page, items) {
    const address = fixture.origin + "/host";
    await page.route(address, route => route.fulfill({
      contentType: "text/html",
      body: `<!doctype html><body style="margin:0"><iframe id="board" style="border:0;width:100vw;height:100vh"></iframe>`,
    }));
    const launch = page.url();
    await page.goto(address);
    await page.locator("#board").evaluate((node, source) => new Promise(done => { node.onload = done; node.src = source; }), launch);
    const view = await (await page.locator("#board").elementHandle()).contentFrame();
    await card(view, items[0]).waitFor();
    for (const item of items.slice(0, 2)) await answer(view, item);
    await hold(view, items[2], 260);
    const before = await top(card(view, items[2]));
    await press(view.locator("#submit"));
    await toast(view).waitFor();
    await card(view, items[0]).waitFor({ state: "detached" });
    await held(view, items[2], before, "framed");
  },
};

async function main() {
  const browser = fixture.browser === "webkit"
    ? await webkit.launch()
    : await chromium.launch({ executablePath: fixture.executablePath || undefined });
  const only = fixture.only;
  const failures = [];
  try {
    await Promise.all(Object.entries(scenarios).filter(([name]) => !only || name === only).map(async ([name, run]) => {
      const page = await browser.newPage(phone
        ? { viewport: { width: 390, height: 844 }, hasTouch: true, reducedMotion: "reduce" }
        : { viewport: { width: 1280, height: 800 }, reducedMotion: "reduce" });
      try {
        page.setDefaultTimeout(8000);
        const errors = [];
        // WebKit reports a request that a reload or navigation cancelled as a page error.
        page.on("pageerror", error => error.message.includes("due to access control checks") || errors.push(error.message));
        if (name === "framed") {
          // The frame consumes the one-use link, so only hand it the address.
          await page.route(fixture.origin + "/stub", r => r.fulfill({ contentType: "text/html", body: "" }));
          await page.goto(fixture.launches[name].replace("/decide#", "/stub#"));
          await page.evaluate(() => history.replaceState(null, "", "/decide" + location.hash));
        } else {
          await page.goto(fixture.launches[name]);
          await card(page, fixture.items[name][0]).waitFor();
        }
        await run(page, fixture.items[name], name);
        assert.deepEqual(errors, []);
      } catch (error) {
        failures.push(`${name}: ${error.stack}`);
        await shot(page, "failed-" + name).catch(() => {});
      } finally {
        await page.close();
      }
    }));
  } finally {
    await browser.close();
  }
  assert.equal(failures.length, 0, "\n" + failures.sort().join("\n\n"));
}

main().catch(error => { console.error(error.message); process.exitCode = 1; });
