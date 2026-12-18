const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright");

async function main() {
  const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
  const { admin, custom, edited, launch, queued, readEdit, redactLive, reopened, revised, sameTab, unseen } = fixture;
  const browser = await chromium.launch({ executablePath: fixture.executablePath || undefined, timeout: 10_000 });
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(8_000);
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    const card = item => page.locator("#decision-" + item.id);
    const state = item => card(item).locator(".count .state").first();
    const shot = async name => { if (fixture.screenshots) await page.screenshot({ path: fixture.screenshots + "/changes-" + name + ".png", fullPage: true }); };

    // A fresh session sees the unread edit without having seen the old card.
    await page.goto(launch);
    await card(edited).waitFor();
    await card(edited).locator(".pill.changed", { hasText: "Changed" }).waitFor();
    await card(edited).getByText("Added a canary option after the pilot.").waitFor();
    const compare = card(edited).locator("details.change-compare");
    assert.equal(await compare.getAttribute("open"), "", "the unread edit's comparison starts open");
    await compare.getByText("Changed: Body, Options").waitFor();
    await compare.locator("ins.diff-line", { hasText: "The pilot found a regression." }).first().waitFor();
    assert.match(await compare.locator("ins.diff-line").first().textContent(), /Added: /, "additions carry a text label");
    await compare.getByText("Added option: Canary first").waitFor();
    await compare.getByText("Removed option: Immediate").waitFor();
    await compare.getByText("Edited option: Gradual rollout").waitFor();
    await compare.getByText("Recommendation: Gradual → Canary first").waitFor();
    // The current body and its annotation target are intact.
    await card(edited).locator(".situation [data-field='body']").getByText("The pilot found a regression.").waitFor();
    await shot("unread-edit");

    // An item edited before anyone read it shows only its current version.
    await card(unseen).getByText("Name the owning team.").waitFor();
    assert.equal(await card(unseen).locator(".pill.changed").count(), 0, "no Changed badge for an unseen edit");
    assert.equal(await card(unseen).locator("details.change-compare").count(), 0, "no comparison for an unseen edit");
    assert.equal(await card(unseen).getByText("Edited before anyone looked.").count(), 0);

    // A disabled Submit says why.
    const submit = page.locator("#submit");
    assert.equal(await submit.isDisabled(), true);
    assert.equal(await submit.getAttribute("data-tip"), "Nothing is queued. Choose a response on a card first.");
    await submit.hover({ force: true });
    await page.locator("#tip[data-show='true']", { hasText: "Nothing is queued" }).waitFor();

    // Mark read clears the badge and default comparison; the previous version stays on demand.
    await card(edited).getByRole("button", { name: "Mark read", exact: true }).click();
    await card(edited).locator(".pill.changed").waitFor({ state: "detached" });
    const previous = card(edited).locator("details.change-compare");
    await previous.locator("summary", { hasText: "Previous version" }).waitFor();
    assert.equal(await previous.getAttribute("open"), null, "the comparison folds after acknowledgment");
    await previous.locator("summary").click();
    await previous.getByText("Removed option: Immediate").waitFor();

    // A queued choice whose option disappears needs review, live and after reload.
    await card(queued).getByRole("textbox", { name: /General comment/ }).fill("Start after the freeze.");
    await card(queued).locator(".opt", { hasText: "Immediate" }).click();
    await card(queued).locator(".fold-check").waitFor();
    await page.locator("body:not([data-answering])").waitFor();
    const response = await page.request.patch(new URL("/api/v1/items/" + queued.id, launch).href, {
      headers: { Authorization: "Bearer " + admin, Cookie: "" },
      data: { expected_revision: queued.revision, fields: revised, change_note: "Immediate was removed." },
    });
    assert.equal(response.status(), 200);
    await state(queued).filter({ hasText: "Draft needs review" }).waitFor();
    assert.equal(await page.locator("#submit").getAttribute("data-tip"), "An item changed after you chose a response. Review it and reconfirm.");
    await card(queued).getByText("Immediate was removed.").waitFor();
    await card(queued).getByText(/Previous response: Immediate/).waitFor();
    assert.equal(await card(queued).getByRole("button", { name: "Reconfirm response" }).isDisabled(), true);
    await page.reload();
    await state(queued).filter({ hasText: "Draft needs review" }).waitFor();
    await card(queued).locator("details.change-compare[open]").waitFor();
    assert.equal(await card(queued).getByRole("textbox", { name: /General comment/ }).inputValue(), "Start after the freeze.");
    assert.equal(await card(queued).getByText("Changed since you answered").count(), 0, "a queued draft is never called answered");
    await card(queued).locator(".opt", { hasText: "Canary first" }).click();
    await card(queued).getByRole("button", { name: "Reconfirm response" }).click();
    await shot("queued-edit");

    // A reopened decision shows the stale earlier answer and preselects nothing.
    await state(reopened).filter({ hasText: "Changed after you answered" }).waitFor();
    const prior = card(reopened).locator(".prior-answer");
    await prior.getByText("Your earlier answer, now stale: Immediate").waitFor();
    assert.equal(await card(reopened).locator("input[type=radio]:checked").count(), 0, "no current answer is preselected");
    await card(reopened).getByText("Immediate is no longer safe.").waitFor();
    await card(reopened).getByRole("button", { name: "Mark read", exact: true }).click();
    await card(reopened).locator(".pill.changed").waitFor({ state: "detached" });
    await prior.getByText("Your earlier answer, now stale: Immediate").waitFor();
    await shot("reopened");

    // A draft disturbed by a revision with no recorded edit keeps an older, read comparison folded.
    await card(readEdit).getByRole("button", { name: "Mark read", exact: true }).click();
    await card(readEdit).locator(".pill.changed").waitFor({ state: "detached" });
    await card(readEdit).locator(".opt", { hasText: "Gradual" }).click();
    await page.locator("body:not([data-answering])").waitFor();
    const readCurrent = await (await page.request.get(new URL("/api/v1/items/" + readEdit.id, launch).href, { headers: { Authorization: "Bearer " + admin, Cookie: "" } })).json();
    const refresh = await page.request.patch(new URL("/api/v1/items/" + readEdit.id, launch).href, {
      headers: { Authorization: "Bearer " + admin, Cookie: "" },
      data: { expected_revision: readCurrent.revision, force_refresh: true },
    });
    assert.equal(refresh.status(), 200);
    for (const reload of [false, true]) {
      if (reload) await page.reload();
      await state(readEdit).filter({ hasText: "Draft needs review" }).waitFor();
      const compare = card(readEdit).locator("details.change-compare");
      await compare.locator("summary", { hasText: "Previous version" }).waitFor();
      assert.equal(await compare.getAttribute("open"), null, "an acknowledged comparison stays folded for the draft");
    }
    await card(readEdit).locator(".opt", { hasText: "Gradual" }).click();
    await card(readEdit).getByRole("button", { name: "Reconfirm response" }).click();

    // An answer submitted from this tab, then reopened, is labelled stale rather than Accepted.
    await card(sameTab).locator(".opt", { hasText: "Gradual" }).click();
    await page.locator("body:not([data-answering])").waitFor();
    await page.getByRole("button", { name: "Submit", exact: true }).click();
    let answered;
    for (let attempt = 0; attempt < 50; attempt++) {
      const current = await page.request.get(new URL("/api/v1/items/" + sameTab.id, launch).href, { headers: { Authorization: "Bearer " + admin, Cookie: "" } });
      answered = await current.json();
      if (answered.terminal) break;
      await page.waitForTimeout(100);
    }
    assert.equal(answered.terminal, true, "the in-page answer was submitted");
    const reopen = await page.request.patch(new URL("/api/v1/items/" + sameTab.id, launch).href, {
      headers: { Authorization: "Bearer " + admin, Cookie: "" },
      data: { expected_revision: answered.revision, reopen_answered: true, fields: revised, change_note: "New options." },
    });
    assert.equal(reopen.status(), 200);
    await state(sameTab).filter({ hasText: "Changed after you answered" }).waitFor();
    assert.equal(await state(sameTab).filter({ hasText: "Accepted" }).count(), 0);
    await card(sameTab).getByText("Your earlier answer, now stale: Gradual").waitFor();

    // Custom kinds show the edit and can be marked read.
    await page.getByRole("tab", { name: /Other/ }).click();
    await card(custom).locator(".pill.changed").waitFor();
    await card(custom).getByText("Clarified the check.").waitFor();
    await card(custom).getByRole("button", { name: "Mark read", exact: true }).click();
    await card(custom).locator(".pill.changed").waitFor({ state: "detached" });

    // The previous version stays available in closed history.
    const current = await (await page.request.get(new URL("/api/v1/items/" + edited.id, launch).href, { headers: { Authorization: "Bearer " + admin, Cookie: "" } })).json();
    const close = await page.request.post(new URL("/api/v1/boards/" + edited.board_id + "/responses", launch).href, {
      headers: { Authorization: "Bearer " + fixture.human, Cookie: "" },
      data: { actions: [{ action_id: "history-answer", item_id: edited.id, expected_revision: current.revision, action: "answer", choice: "canary" }] },
    });
    assert.equal((await close.json()).results[0].outcome, "resolved");
    await page.getByRole("tab", { name: /Decisions/ }).click();
    await page.locator("#decision-" + edited.id + ".resolved-elsewhere").waitFor();
    await page.getByRole("button", { name: "Board actions" }).click();
    await page.getByRole("menuitem", { name: "Show history" }).click();
    const history = page.locator("#board-history #decision-" + edited.id);
    await history.locator("summary", { hasText: "Previous version" }).click();
    await history.getByText("Removed option: Immediate").waitFor();
    page.once("dialog", dialog => dialog.dismiss());
    await history.getByRole("button", { name: "Redact previous version" }).click();
    await history.getByText("Removed option: Immediate").waitFor();
    page.once("dialog", dialog => dialog.accept());
    await history.getByRole("button", { name: "Redact previous version" }).click();
    await history.getByText("Previous version redacted", { exact: true }).waitFor();
    assert.doesNotMatch(await history.textContent(), /Removed option: Immediate/);

    await page.getByRole("button", { name: "Board actions" }).click();
    await page.getByRole("menuitem", { name: "Hide history" }).click();
    const annotate = async comment => {
      const bodyField = card(redactLive).locator('[data-field="body"]');
      await bodyField.focus();
      await bodyField.press("Enter");
      await page.locator("#selection-toolbar").getByRole("button", { name: "Comment", exact: true }).click();
      const composer = page.locator("#annotation-panel .annotation-composer");
      await composer.getByRole("textbox", { name: "Comment" }).fill(comment);
      await composer.getByRole("button", { name: "Save comment" }).click();
    };
    await annotate("This is my own feedback.");
    const draftStorage = () => page.evaluate(() => Object.entries(localStorage)
      .filter(([key]) => key.startsWith("review.port.drafts.")).map(([, value]) => value).join(""));
    assert.match(await draftStorage(), /private-draft-excerpt/, "the persisted draft originally captured an authored quote");
    const redactURL = new URL("/api/v1/items/" + redactLive.id, launch).href;
    let captured, release, delivered;
    const capturedComparison = new Promise(resolve => { captured = resolve; });
    const releaseComparison = new Promise(resolve => { release = resolve; });
    const deliveredComparison = new Promise(resolve => { delivered = resolve; });
    await page.route(redactURL + "/change", async route => {
      const old = await route.fetch();
      captured(await old.json());
      await releaseComparison;
      try { await route.fulfill({ response: old }); }
      finally { delivered(); }
    });
    const edit = await page.request.patch(redactURL, {
      headers: { Authorization: "Bearer " + admin, Cookie: "" },
      data: { expected_revision: redactLive.revision, body: "Public text" },
    });
    assert.equal(edit.status(), 200);
    await card(redactLive).locator("details.change-compare[open]").waitFor();
    assert.equal((await capturedComparison).before.body, "private-draft-excerpt");
    const redact = await page.request.patch(redactURL, {
      headers: { Authorization: "Bearer " + admin, Cookie: "" },
      data: { expected_revision: (await edit.json()).revision, redact_previous: true },
    });
    assert.equal(redact.status(), 200);
    await card(redactLive).getByText("Previous version redacted", { exact: true }).waitFor();
    release();
    await deliveredComparison;
    await page.unroute(redactURL + "/change");
    for (const reload of [false, true]) {
      if (reload) await page.reload();
      await card(redactLive).getByText("Previous version redacted", { exact: true }).waitFor();
      assert.doesNotMatch(await card(redactLive).textContent(), /private-draft-excerpt/);
      const drafts = await draftStorage();
      assert.doesNotMatch(drafts, /private-draft-excerpt/);
      assert.match(drafts, /This is my own feedback/);
    }
    // Also cover a saved draft containing stale and current annotations together.
    // Decide's controls require resolving the stale draft before making a new selection.
    await page.evaluate(id => {
      const storageKey = Object.keys(localStorage).find(key => key.startsWith("review.port.drafts."));
      const drafts = JSON.parse(localStorage.getItem(storageKey));
      const record = Object.values(drafts).find(draft => draft.item.id === id);
      record.draft.annotations = [{ annotation_id: "current-source", type: "COMMENT", quote: record.item.body,
        start_path: "body", end_path: "body", start_offset: 0, end_offset: record.item.body.length,
        revision: record.item.revision, comment: "Feedback on the second version." }];
      localStorage.setItem(storageKey, JSON.stringify(drafts));
    }, redactLive.id);
    await page.reload();
    await card(redactLive).getByText("Previous version redacted", { exact: true }).waitFor();
    assert.match(await draftStorage(), /Feedback on the second version/);
    const second = await page.request.patch(redactURL, {
      headers: { Authorization: "Bearer " + admin, Cookie: "" },
      data: { expected_revision: (await redact.json()).revision, redact_previous: true, body: "Final text" },
    });
    assert.equal(second.status(), 200);
    await card(redactLive).getByText("Final text", { exact: true }).waitFor();
    const newerDrafts = await draftStorage();
    assert.match(newerDrafts, /This is my own feedback/);
    assert.match(newerDrafts, /Feedback on the second version/);
    assert.doesNotMatch(newerDrafts, /private-draft-excerpt|Public text/);

    // Option order, reason and answer-note rule changes are described; long unchanged runs fold.
    const described = await page.evaluate(() => {
      const C = globalThis.BoardChanges;
      const before = { options: [{ id: "a", label: "A" }, { id: "b", label: "B" }], recommended: "a", reason: "old" };
      const after = { options: [{ id: "b", label: "B" }, { id: "a", label: "A" }], recommended: "a", reason: "new", require_alternate_note: true };
      const diff = C.optionDiff(before, after);
      const body = Array.from({ length: 12 }, (_, n) => "line " + n).join("\n");
      const node = C.render({ before: { revision: 1, kind: "fyi", subject: "s", body, fields: {} },
        after: { revision: 2, kind: "fyi", subject: "s", body: body.replace("line 6", "line six"), fields: {} } }, null,
        (tag, cls, text) => { const n = document.createElement(tag); if (cls) n.className = cls; if (text !== undefined) n.textContent = text; return n; });
      return { order: diff.order, reason: !!diff.reason, noteRule: diff.noteRule, added: diff.added.length, removed: diff.removed.length,
        edited: diff.edited.length, skips: [...node.querySelectorAll(".diff-skip")].map(n => n.textContent) };
    });
    assert.deepEqual(described, { order: ["B", "A"], reason: true, noteRule: { before: false, after: true }, added: 0, removed: 0, edited: 0,
      skips: ["… 5 unchanged lines", "… 4 unchanged lines"] });

    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exit(1); });
