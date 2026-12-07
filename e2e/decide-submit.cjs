const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const card = (page, item) => page.locator("#decision-" + item.id);
const settled = page => page.locator("body:not([data-answering])").waitFor();
const focused = locator => locator.evaluate(node => node === document.activeElement);

// Picking the only open decision on screen leaves focus on its folded receipt.
async function pick(page, item) {
  await card(page, item).locator(".opt", { hasText: "Gradual" }).click();
  await card(page, item).locator(".fold-check").waitFor();
  await settled(page);
  assert(await focused(card(page, item)), "the receipt should have focus");
}

async function submits(page, key, item) {
  const sent = page.waitForResponse(response => response.url().endsWith("/responses"), { timeout: 3000 })
    .catch(() => assert.fail(key + " did not submit " + item.subject));
  await page.keyboard.press(key);
  const body = await (await sent).json();
  assert.deepEqual(body.results.map(result => [result.item_id, result.outcome]), [[item.id, "resolved"]]);
  await card(page, item).waitFor({ state: "detached" });
}

async function post(page, subject) {
  const response = await page.request.post(new URL(fixture.boardPath + "/items", page.url()).href, {
    headers: { Authorization: "Bearer " + fixture.admin },
    data: { ...fixture.template, subject },
  });
  assert.equal(response.status(), 201);
  const item = await response.json();
  await card(page, item).waitFor();
  return item;
}

async function main() {
  const browser = await chromium.launch({ executablePath: fixture.executablePath || undefined, timeout: 10_000 });
  try {
    const page = await browser.newPage({ reducedMotion: "reduce" });
    page.setDefaultTimeout(6000);
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    await page.goto(fixture.launch);
    await card(page, fixture.first).waitFor();

    // Plain Enter still reopens the receipt and sends nothing.
    await pick(page, fixture.first);
    await page.keyboard.press("Enter");
    await card(page, fixture.first).locator("textarea").waitFor();
    assert.equal(await page.locator("#tally").textContent(), "1 queued · 1 board");
    await card(page, fixture.first).locator("textarea").press("Escape");
    await card(page, fixture.first).locator(".fold-check").waitFor();
    assert(await focused(card(page, fixture.first)), "the receipt should have focus again");
    await submits(page, "Meta+Enter", fixture.first);

    const second = await post(page, "Submit with Control");
    await pick(page, second);
    await submits(page, "Control+Enter", second);

    for (const key of ["Meta+Enter", "Control+Enter"]) {
      const item = await post(page, "From a passage with " + key);
      await pick(page, item);
      await page.keyboard.press("Enter");
      const passage = card(page, item).locator('[data-field="body"]');
      await passage.focus();
      await submits(page, key, item);
    }

    const noted = await post(page, "From an annotation");
    await card(page, noted).locator('[data-field="body"]').press("Enter");
    await page.locator("#selection-toolbar").getByRole("button", { name: "Delete", exact: true }).click();
    await pick(page, noted);
    await page.keyboard.press("Enter");
    await page.keyboard.press("a");
    await page.locator("#annotation-panel [tabindex='0']").first().focus();
    await submits(page, "Control+Enter", noted);

    const last = await post(page, "Submit and close");
    await pick(page, last);
    await page.keyboard.press("Shift+Meta+Enter");
    await page.getByRole("heading", { name: "Actions sent — you can close this tab" }).waitFor();
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
