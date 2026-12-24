const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium, webkit } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const phone = fixture.width === "phone";

async function main() {
  const browser = fixture.browser === "webkit"
    ? await webkit.launch()
    : await chromium.launch({ executablePath: fixture.executablePath || undefined });
  try {
    const page = await browser.newPage(phone
      ? { viewport: { width: 390, height: 844 }, hasTouch: true }
      : { viewport: { width: 1280, height: 900 } });
    page.setDefaultTimeout(8000);
    const errors = [], sent = [];
    // WebKit reports a request that a reload cancelled as a page error.
    page.on("pageerror", error => error.message.includes("due to access control checks") || errors.push(error.message));
    page.on("request", r => r.url().endsWith("/responses") && sent.push(...r.postDataJSON().actions));
    await page.goto(fixture.launch);

    const card = item => page.locator("#decision-" + item.id);
    const note = item => page.locator("#note-" + item.id);
    const response = (item, key) => card(item).locator(`[data-response="${key}"]`);
    const settled = () => page.locator("body:not([data-answering])").waitFor();
    const tab = name => page.locator(`[data-tab="${name}"]`).click();
    const collapsed = item => card(item).evaluate(n => n.classList.contains("collapsed"));
    const press = async control => {
      if (phone) await control.tap();
      else await control.click();
      await settled();
    };
    const open = async item => {
      if (await collapsed(item)) await card(item).click({ position: { x: 12, y: 12 } });
      await card(item).locator("textarea").waitFor();
    };
    const outcome = item => card(item).evaluate(n => n.querySelector(n.classList.contains("collapsed") ? ".fold-answer" : ".will-send [data-outcome]")?.textContent);
    const shot = async (item, name) => {
      if (!fixture.screenshots) return;
      await card(item).evaluate(node => node.scrollIntoView({ block: "center" }));
      await page.waitForTimeout(600);
      await page.screenshot({ path: `${fixture.screenshots}/keep-${fixture.browser}-${fixture.width}-${name}.png` });
    };
    const paste = item => note(item).evaluate(async textarea => {
      const canvas = document.createElement("canvas");
      canvas.width = canvas.height = 40;
      canvas.getContext("2d").fillRect(5, 5, 30, 30);
      const blob = await new Promise(resolve => canvas.toBlob(resolve, "image/png"));
      const clipboardData = new DataTransfer();
      clipboardData.items.add(new File([blob], "shot.png", { type: "image/png" }));
      textarea.dispatchEvent(new ClipboardEvent("paste", { clipboardData, bubbles: true, cancelable: true }));
    });
    // Submit, then check each request and the receipt the server stored for it.
    const submit = async expected => {
      await settled();
      const from = sent.length;
      const done = page.waitForResponse(r => r.url().endsWith("/responses"));
      await page.keyboard.press("Control+Enter");
      const reply = await done, body = await reply.json();
      const board = reply.url().match(/boards\/(\d+)\//)[1];
      const requests = sent.slice(from);
      assert.deepEqual(requests.map(r => [r.item_id, r.action, r.note || ""]).sort(), expected.map(([item, action, text]) => [item.id, action, text]).sort(), JSON.stringify(requests));
      for (const result of body.results) {
        const receipt = await page.evaluate(async url => (await fetch(url, { credentials: "same-origin" })).json(), `/api/v1/boards/${board}/receipts/${result.action_id}`);
        const request = requests.find(r => r.action_id === result.action_id);
        assert.deepEqual([receipt.action, receipt.note || ""], [request.action, request.note || ""]);
        assert.equal((receipt.annotations || []).length, (request.annotations || []).length);
        assert.equal((receipt.attachments || []).length, (request.attachment_ids || []).length);
      }
      await page.locator("#tally").getByText(/^0 queued/).waitFor({ state: "attached" });
      await settled();
      return requests;
    };

    await tab("action");
    const { reopen, key, double, repeat, after, sendBack, comment } = fixture;

    // Done, the card reopened, then Done again "to confirm".
    await note(reopen).fill("context for reopen");
    await press(response(reopen, "done"));
    assert.equal(await outcome(reopen), "Done, with your note");
    await open(reopen);
    assert.equal(await outcome(reopen), "Done, with your note");
    await shot(reopen, "done-with-note");
    await press(response(reopen, "done"));
    assert.equal(await outcome(reopen), "Done, with your note");

    // The number key on the folded card.
    await note(key).fill("context for key");
    await press(response(key, "done"));
    await card(key).evaluate(n => n.focus());
    await page.keyboard.press("1");
    await settled();
    assert.equal(await outcome(key), "Done, with your note");

    await note(double).fill("context for double");
    if (phone) {
      await response(double, "done").tap();
      await response(double, "done").tap({ timeout: 1000 }).catch(() => {});
    } else await response(double, "done").dblclick();
    await settled();
    assert.equal(await outcome(double), "Done, with your note");

    // Two real presses on the same spot, apart enough to reach the folded card.
    await note(repeat).fill("context for repeat");
    for (let n = 0; n < 3; n++) {
      await open(repeat);
      await response(repeat, "done").focus();
      await page.keyboard.press(["Enter", "Space", "Enter"][n]);
      await settled();
    }
    assert.equal(await outcome(repeat), "Done, with your note");

    // Done first, then a note, an image and an annotation.
    await press(response(after, "done"));
    assert.equal(await outcome(after), "Done");
    await open(after);
    const staged = page.waitForResponse(r => r.request().method() === "PUT" && r.url().includes("/reply-attachments/"));
    await paste(after);
    assert.equal((await staged).status(), 204);
    await note(after).fill("context added after");
    await card(after).locator('[data-field="body"]').evaluate(field => {
      const text = document.createTreeWalker(field, NodeFilter.SHOW_TEXT).nextNode(), range = document.createRange();
      range.setStart(text, 0);
      range.setEnd(text, 7);
      getSelection().removeAllRanges();
      getSelection().addRange(range);
      field.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
    });
    await page.locator("#selection-toolbar").getByRole("button", { name: /delet/i }).click();
    assert.equal(await outcome(after), "Done, with your note, 1 image and 1 annotation");

    // Send back twice keeps Send back.
    await note(sendBack).fill("context for send back");
    await press(response(sendBack, "send_back"));
    await open(sendBack);
    await press(response(sendBack, "send_back"));
    assert.equal(await outcome(sendBack), "Send back, with your note");

    // A note alone is a comment, and says so.
    await note(comment).fill("A question before I do this.\n" + "More context. ".repeat(60));
    assert.equal(await outcome(comment), "Comment only · stays open");
    await shot(comment, "comment-only");
    const pictured = page.waitForResponse(r => r.request().method() === "PUT" && r.url().includes("/reply-attachments/"));
    await paste(comment);
    assert.equal((await pictured).status(), 204);
    assert.equal(await outcome(comment), "Comment only, with 1 image · stays open");

    // The Queued responses page uses the same words.
    if (phone) await page.locator("#queue-more").click();
    await page.locator("#review").click();
    const rows = await page.locator(".receipt").evaluateAll(list => list.map(n => n.querySelector("[data-outcome]").textContent));
    assert.deepEqual(rows.filter(text => text.startsWith("Done, with your note")).length, 5, rows.join("|"));
    assert(rows.includes("Comment only, with 1 image · stays open"), rows.join("|"));
    await page.getByRole("button", { name: /Keep reviewing/ }).click();

    // The card being read closes: the next one takes over in view, beside the toast.
    await open(after);
    // A typed note whose Done was never pressed, folded once another card is opened.
    assert.equal(await collapsed(comment), true);
    assert.equal(await outcome(comment), "Comment only, with 1 image · stays open");
    const mark = item => card(item).locator(".fold-check").evaluate(n => n.classList.contains("stays-open"));
    assert.equal(await mark(comment), true, "a comment receipt should not look finished");
    assert.equal(await mark(reopen), false);
    await shot(comment, "comment-only-folded");
    const long = "A question before I do this.\n" + "More context. ".repeat(60);
    const requests = await submit([[reopen, "done", "context for reopen"], [key, "done", "context for key"], [double, "done", "context for double"],
      [repeat, "done", "context for repeat"], [after, "done", "context added after"], [sendBack, "send_back", "context for send back"], [comment, "comment", long]]);
    assert.equal(requests.find(r => r.item_id === after.id).attachment_ids.length, 1);
    await page.locator(".toast").getByText("Answers sent").waitFor();
    for (const item of [reopen, key, double, repeat, after]) assert.equal(await card(item).count(), 0, "a done action should leave");
    const active = page.locator("#main .decision.kb-active");
    // The next unanswered card: the sent-back one is waiting on the agent.
    assert.equal(await active.evaluate(n => n.id), "decision-" + comment.id);
    assert(await active.evaluate(n => { const box = n.getBoundingClientRect(); return box.top < innerHeight && box.bottom > 0; }), "the active card should stay in view");
    if (fixture.screenshots) {
      await page.waitForTimeout(600);
      await page.screenshot({ path: `${fixture.screenshots}/keep-${fixture.browser}-${fixture.width}-after-submit.png` });
    }

    // What was sent stays on the open card, also after a reload.
    const you = card(comment).locator(".sent-comments");
    await you.getByText("You commented").waitFor();
    await you.getByText("A question before I do this.").waitFor();
    await page.reload();
    await tab("action");
    await you.getByText("A question before I do this.").waitFor();
    const image = you.getByRole("img", { name: "Attached image 1" });
    await image.scrollIntoViewIfNeeded();
    await image.evaluate(img => img.complete && img.naturalWidth ? null : new Promise((resolve, reject) => { img.onload = resolve; img.onerror = () => reject(Error("sent image did not load")); }));
    assert(await you.locator(".sent-comment").evaluate(n => n.getBoundingClientRect().height < 400), "a long comment should not fill the page");
    assert.equal(await note(comment).inputValue(), "");
    await shot(comment, "comment-sent");
    const stored = await page.evaluate(() => Object.values(localStorage).join(""));
    assert(!stored.includes("A question before I do this."), "sent comments should not be kept in browser storage");

    // Clear queued response is the undo, beside what will be sent.
    await note(comment).fill("never mind");
    await press(response(comment, "done"));
    await open(comment);
    await card(comment).locator(".will-send").getByRole("button", { name: "Clear queued response" }).click();
    await page.locator("#tally").getByText(/^0 queued/).waitFor({ state: "attached" });

    const { conflict } = fixture;
    await note(conflict).fill("context for conflict");
    await paste(conflict);
    await card(conflict).getByRole("button", { name: "Remove image" }).waitFor();
    await press(response(conflict, "done"));
    await page.route("**/responses", async route => {
      const changed = await fetch(`${new URL(fixture.launch).origin}/api/v1/items/${conflict.id}`, { method: "PATCH",
        headers: { Authorization: `Bearer ${fixture.admin}`, "Content-Type": "application/json" },
        body: JSON.stringify({ expected_revision: conflict.revision, body: "The quote changed." }) });
      assert.equal(changed.status, 200);
      await route.continue();
    }, { times: 1 });
    const refused = page.waitForResponse(r => r.url().endsWith("/responses"));
    await page.keyboard.press("Control+Enter");
    assert.equal((await (await refused).json()).results[0].outcome, "conflict");
    await card(conflict).getByRole("button", { name: "Reconfirm response" }).waitFor();
    assert.match(await outcome(conflict), /^Done, with your note/);
    assert.equal(await response(conflict, "done").getAttribute("aria-pressed"), "true");
    await card(conflict).getByRole("button", { name: "Clear queued response" }).click();
    await page.locator("#tally").getByText(/^0 queued/).waitFor({ state: "attached" });

    await tab("fyi");
    const { fyiDismiss, fyiBoth, todoStart, todoDropped } = fixture;
    for (let n = 0; n < 2; n++) {
      if (n) await open(fyiDismiss);
      await press(response(fyiDismiss, "dismiss"));
    }
    assert.equal(await outcome(fyiDismiss), "Dismiss");
    await note(fyiBoth).fill("context for fyi");
    for (let n = 0; n < 2; n++) {
      if (n) await open(fyiBoth);
      await press(response(fyiBoth, "comment_and_dismiss"));
    }
    assert.equal(await outcome(fyiBoth), "Dismiss, with your note");
    await submit([[fyiDismiss, "dismiss", ""], [fyiBoth, "comment_and_dismiss", "context for fyi"]]);

    await tab("todo");
    await note(todoStart).fill("context for start");
    await press(response(todoStart, "start"));
    await open(todoStart);
    await press(response(todoStart, "start"));
    assert.equal(await outcome(todoStart), "Start it, with your note · stays open");
    for (let n = 0; n < 2; n++) {
      if (n) await open(todoDropped);
      await press(response(todoDropped, "dropped"));
    }
    assert.equal(await outcome(todoDropped), "Dropped");
    await submit([[todoStart, "start", "context for start"], [todoDropped, "dropped", ""]]);
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exit(1); });
