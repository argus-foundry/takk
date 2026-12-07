const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const card = (page, item) => page.locator("#decision-" + item.id);
const settled = page => page.locator("body:not([data-answering])").waitFor();
const focused = locator => locator.evaluate(node => node === document.activeElement);

async function post(page, subject) {
  const posted = await page.request.post(new URL(fixture.boardPath + "/items", page.url()).href, {
    headers: { Authorization: "Bearer " + fixture.admin },
    data: { ...fixture.decision, subject },
  });
  assert.equal(posted.status(), 201);
  const item = await posted.json();
  await card(page, item).waitFor();
  return item;
}

async function pick(page, item) {
  await card(page, item).locator(".opt").first().click();
  await card(page, item).locator(".fold-check").waitFor();
  await settled(page);
}

async function submits(page, item, key) {
  const submission = page.waitForResponse(response => response.url().endsWith("/responses"), { timeout: 3000 })
    .catch(() => assert.fail(key + " did not submit"));
  await page.keyboard.press(key);
  const body = await (await submission).json();
  assert.deepEqual(body.results.map(result => result.item_id), [item.id]);
  await page.locator("#tally").getByText(/^0 queued/).waitFor();
}

async function main() {
  const browser = await chromium.launch({ executablePath: fixture.executablePath || undefined, timeout: 10_000 });
  try {
    const page = await browser.newPage({ reducedMotion: "reduce" });
    page.setDefaultTimeout(6000);
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    let submissions = 0;
    page.on("request", request => { if (request.url().endsWith("/responses")) submissions++; });
    await page.goto(fixture.launch);

    // Picking the only open decision leaves focus on its folded receipt.
    for (const key of ["Meta+Enter", "Control+Enter"]) {
      const item = await post(page, "Submit with " + key);
      await pick(page, item);
      assert(await focused(card(page, item)), "the folded receipt should have focus");
      await submits(page, item, key);
    }

    // Plain Enter still reopens the receipt.
    const reopened = await post(page, "Reopen with Enter");
    await pick(page, reopened);
    const sent = submissions;
    await page.keyboard.press("Enter");
    await card(page, reopened).locator(".opt").first().waitFor();
    assert.equal(submissions, sent);

    // Selectable text takes plain Enter too, and must leave the shortcut alone.
    const other = await post(page, "Focus on other text");
    const field = card(page, other).locator('[data-field="body"]');
    await field.focus();
    await submits(page, reopened, "Control+Enter");
    assert.equal(await page.locator("#selection-toolbar").isVisible(), false);
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
