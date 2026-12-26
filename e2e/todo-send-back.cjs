const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium, webkit } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const phone = fixture.width === "phone";
const card = (page, item) => page.locator("#decision-" + item.id);
const note = (page, item) => page.locator("#note-" + item.id);
const settled = page => page.locator("body:not([data-answering])").waitFor();

async function shot(page, item, name) {
  if (!fixture.screenshots) return;
  await card(page, item).evaluate(node => node.scrollIntoView({ block: "start" }));
  await page.screenshot({ path: `${fixture.screenshots}/todo-send-back-${fixture.browser}-${fixture.width}-${name}.png` });
}

// Each check reads a live element in one step: an update can replace it at any moment.
const expectCount = (page, n) => page.locator('[data-tab="todo"] .count-badge', { hasText: new RegExp(`^${n}$`) }).waitFor();
const expectState = (page, item, text) => card(page, item).locator(".state", { hasText: new RegExp(`^${text}$`, "i") }).waitFor();
const buttons = (page, item) => card(page, item).locator(".fyi-actions button").evaluateAll(bs => bs.map(b => b.dataset.response));

async function submit(page, ids) {
  await settled(page);
  const response = page.waitForResponse(r => r.url().endsWith("/responses"));
  await page.keyboard.press("Control+Enter");
  const body = await (await response).json();
  assert.deepEqual(body.results.map(r => r.item_id), ids, JSON.stringify(body));
  await page.locator("#tally").getByText(/^0 queued/).waitFor({ state: "attached" });
  await settled(page);
}

// A queued item folds to one line, so open it before working in it again.
async function expand(page, item) {
  const node = card(page, item);
  if (await node.evaluate(n => n.classList.contains("collapsed"))) await node.click({ position: { x: 12, y: 12 } });
}

async function suggestDeletion(page, item) {
  await expand(page, item);
  await card(page, item).locator('[data-field="body"]').evaluate(field => {
    const walker = document.createTreeWalker(field, NodeFilter.SHOW_TEXT);
    const text = walker.nextNode(), range = document.createRange();
    range.setStart(text, 0);
    range.setEnd(text, 7);
    getSelection().removeAllRanges();
    getSelection().addRange(range);
    field.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
  });
  await page.locator("#selection-toolbar").getByRole("button", { name: /delet/i }).click();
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
    await page.locator('[data-tab="todo"]').click();
    const { later, annotated, begun } = fixture;
    const target = card(page, later);
    const sendBack = target.locator('[data-response="send_back"]');
    await sendBack.waitFor();
    assert.deepEqual(await target.locator(".fyi-actions button").evaluateAll(bs => bs.map(b => [b.dataset.response, b.dataset.keys, b.querySelector("span").textContent])),
      [["done", "1", "Done"], ["dropped", "2", "Dropped"], ["start", "3", "Start it"], ["send_back", "4", "Send back"]]);
    assert.match(await sendBack.getAttribute("data-tip"), /not marked done/);
    await expectCount(page, 3);
    await shot(page, later, "button");

    // No reason: the note box takes focus, the inline error shows and nothing can be sent.
    if (phone) await sendBack.click();
    else await page.keyboard.press("4");
    const hint = target.locator(".hint[role=alert]");
    await hint.getByText("Add a reason to send this back").waitFor();
    assert(await note(page, later).evaluate(n => n === document.activeElement), "the note box should have focus");
    await target.locator("label[for=note-" + later.id + "]", { hasText: "Why are you sending this back? (required)" }).waitFor();
    assert.equal(await page.locator("#submit").isDisabled(), true);
    await shot(page, later, "missing-reason");

    await note(page, later).fill("The flags are still in use.");
    await submit(page, [later.id]);
    const sent = target.locator(".sent-back");
    await sent.getByText("Sent back — not started, not done").waitFor();
    await sent.getByText("The flags are still in use.").waitFor();
    await expectState(page, later, "sent back");
    await expectCount(page, 2);
    assert.equal(await target.locator('[data-act="defer"]').count(), 0);
    assert.deepEqual(await buttons(page, later), ["done", "dropped", "start"]);
    await shot(page, later, "sent-back");

    // A plain note on a sent-back todo is still a comment.
    await note(page, later).fill("Ask again next month.");
    await submit(page, [later.id]);
    await sent.getByText("The flags are still in use.").waitFor();
    await card(page, later).locator(".sent-comments").getByText("Ask again next month.").waitFor();
    await expectCount(page, 2);

    // An annotation is a reason on its own.
    await suggestDeletion(page, annotated);
    await expand(page, annotated);
    await card(page, annotated).locator('[data-response="send_back"]').click();
    await submit(page, [annotated.id]);
    await card(page, annotated).locator(".sent-back blockquote").getByText("Remove").waitFor();
    await expectCount(page, 1);

    // A started todo cannot be sent back.
    await card(page, begun).locator('[data-response="start"]').click();
    await submit(page, [begun.id]);
    await expectState(page, begun, "started");
    await card(page, begun).locator('[data-response="send_back"]').waitFor({ state: "detached" });
    await expectCount(page, 1);

    // Sent-back cards survive a reload.
    await page.reload();
    await page.locator('[data-tab="todo"]').click();
    await sent.getByText("The flags are still in use.").waitFor();
    await expectCount(page, 1);

    // The person changes their mind: start one, finish the other.
    await expand(page, later);
    await target.locator('[data-response="start"]').click();
    await submit(page, [later.id]);
    await expectState(page, later, "started");
    await sent.waitFor({ state: "detached" });
    await expectCount(page, 2);

    await expand(page, annotated);
    await card(page, annotated).locator('[data-response="done"]').click();
    await submit(page, [annotated.id]);
    await card(page, annotated).waitFor({ state: "detached" });
    await expectCount(page, 2);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false, "the page scrolls sideways");
    assert.deepEqual(errors, [], JSON.stringify(errors));
  } finally {
    await browser.close();
  }
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
