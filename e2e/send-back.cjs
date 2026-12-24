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
  await page.screenshot({ path: `${fixture.screenshots}/send-back-${fixture.browser}-${fixture.width}-${name}.png` });
}

const openCount = page => page.locator('[data-tab="action"] .count-badge').innerText();
const railCount = page => page.locator("#desktop-nav .rail-row[aria-current=true]").getAttribute("aria-label");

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

async function pasteImage(page, item) {
  await note(page, item).evaluate(async textarea => {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 40;
    canvas.getContext("2d").fillRect(5, 5, 30, 30);
    const blob = await new Promise(resolve => canvas.toBlob(resolve, "image/png"));
    const clipboardData = new DataTransfer();
    clipboardData.items.add(new File([blob], "shot.png", { type: "image/png" }));
    textarea.dispatchEvent(new ClipboardEvent("paste", { clipboardData, bubbles: true, cancelable: true }));
  });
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
    await page.locator('[data-tab="action"]').click();
    const { quote, annotated, pictured } = fixture;
    const target = card(page, quote);
    const sendBack = target.locator('[data-response="send_back"]');
    await sendBack.waitFor();
    assert.deepEqual(await target.locator(".fyi-actions button").evaluateAll(bs => bs.map(b => [b.dataset.response, b.dataset.keys, b.querySelector("span").textContent])),
      [["done", "1", "Done"], ["send_back", "2", "Send back"]]);
    assert.match(await sendBack.getAttribute("data-tip"), /not marked done/);
    assert.equal(await openCount(page), "3");
    assert.equal(await target.locator(".pill.blocking").count(), 1);
    await shot(page, quote, "button");

    // No reason: the note box takes focus, the inline error shows and nothing can be sent.
    if (phone) await sendBack.click();
    else {
      await page.keyboard.press("2");
    }
    const hint = target.locator(".hint[role=alert]");
    await hint.getByText("Add a reason to send this back").waitFor();
    assert(await note(page, quote).evaluate(n => n === document.activeElement), "the note box should have focus");
    assert.equal(await target.locator("label[for=note-" + quote.id + "]").innerText(), "Why are you sending this back? (required)");
    assert.equal(await page.locator("#submit").isDisabled(), true);
    await shot(page, quote, "missing-reason");

    await note(page, quote).fill("The quote expired.");
    assert.equal(await hint.isVisible(), false);
    await submit(page, [quote.id]);
    const sent = target.locator(".sent-back");
    await sent.getByText("Sent back — not done").waitFor();
    await sent.getByText("The quote expired.").waitFor();
    assert.match(await page.locator("#decide-dots button").first().getAttribute("aria-label"), /sent back$/);
    assert.equal(await target.locator(".state").innerText().then(s => s.toLowerCase()), "sent back");
    assert.equal(await target.locator(".pill.blocking").count(), 0);
    assert.equal(await target.evaluate(n => n.classList.contains("blocking")), false);
    assert.equal(await target.locator('[data-act="defer"]').count(), 0);
    assert.deepEqual(await target.locator(".fyi-actions button").evaluateAll(bs => bs.map(b => b.dataset.response)), ["done"]);
    assert.equal(await openCount(page), "2");
    if (!phone) assert.match(await railCount(page), /2 actions/);
    await shot(page, quote, "sent-back");

    // A plain note on a sent-back action is still a comment.
    await note(page, quote).fill("Finance has the new one.");
    await submit(page, [quote.id]);
    await sent.waitFor();

    // Removing the last thing a comment was made of leaves nothing queued.
    if (!phone) {
      await note(page, annotated).fill("Draft.");
      await suggestDeletion(page, annotated);
      await expand(page, annotated);
      await note(page, annotated).fill("");
      await page.locator("#annotation-panel").getByRole("button", { name: "Remove" }).click();
      await page.locator("#tally").getByText(/^0 queued/).waitFor({ state: "attached" });
    }

    // The same for a comment made of a note and then an image.
    await note(page, annotated).fill("Draft.");
    const staged = page.waitForResponse(r => r.request().method() === "PUT" && r.url().includes("/reply-attachments/"));
    await pasteImage(page, annotated);
    assert.equal((await staged).status(), 204);
    await expand(page, annotated);
    await note(page, annotated).fill("");
    await card(page, annotated).getByRole("button", { name: "Remove image" }).click();
    await page.locator("#tally").getByText(/^0 queued/).waitFor({ state: "attached" });

    // An annotation is a reason on its own.
    await suggestDeletion(page, annotated);
    await expand(page, annotated);
    await card(page, annotated).locator('[data-response="send_back"]').click();
    await submit(page, [annotated.id]);
    await card(page, annotated).locator(".sent-back blockquote").getByText("Approve").waitFor();

    // So is an image.
    const uploaded = page.waitForResponse(r => r.request().method() === "PUT" && r.url().includes("/reply-attachments/"));
    await pasteImage(page, pictured);
    assert.equal((await uploaded).status(), 204);
    await expand(page, pictured);
    await card(page, pictured).locator('[data-response="send_back"]').click();
    await settled(page);
    // Cards already waiting on the agent are not offered as the next one.
    for (const item of [quote, annotated]) {
      assert.doesNotMatch(await card(page, item).getAttribute("class"), /kb-active|waiting/);
    }
    await submit(page, [pictured.id]);
    const image = card(page, pictured).locator(".sent-back img");
    await image.scrollIntoViewIfNeeded();
    await page.waitForFunction(id => document.querySelector(`#decision-${id} .sent-back img`)?.naturalWidth > 0, pictured.id);
    assert.equal(await openCount(page), "0");
    // A board holding only sent-back actions stays in view, with its cards.
    await page.reload();
    await page.locator('[data-tab="action"]').click();
    await sent.waitFor();
    assert.equal(await page.locator(".empty-state").count(), 0);

    // The agent rewrites one, and it comes back to the person.
    const current = await (await page.request.get(new URL("/api/v1/items/" + annotated.id, page.url()).href,
      { headers: { Authorization: "Bearer " + fixture.admin } })).json();
    const updated = await page.request.patch(new URL("/api/v1/items/" + annotated.id, page.url()).href, {
      headers: { Authorization: "Bearer " + fixture.admin },
      data: { expected_revision: current.revision, body: "Rotate the signing key in the new console." },
    });
    assert.equal(updated.status(), 200, await updated.text());
    await card(page, annotated).locator('[data-response="send_back"]').waitFor();
    assert.equal(await card(page, annotated).locator(".sent-back").count(), 0);
    assert.equal(await openCount(page), "1");

    // The person changes their mind.
    await card(page, quote).locator('[data-response="done"]').click();
    await submit(page, [quote.id]);
    await card(page, quote).waitFor({ state: "detached" });
    assert.equal(await openCount(page), "1");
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
