const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright");

async function main() {
  const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
  const { admin, edited, launch, queued, reopened, revised } = fixture;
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
    await card(queued).getByText("Immediate was removed.").waitFor();
    await card(queued).getByText(/Previous response: Immediate/).waitFor();
    assert.equal(await card(queued).getByRole("button", { name: "Reconfirm response" }).isDisabled(), true);
    await page.reload();
    await state(queued).filter({ hasText: "Draft needs review" }).waitFor();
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

    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exit(1); });
