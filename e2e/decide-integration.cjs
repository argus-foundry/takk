const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const card = (page, item) => page.locator("#decision-" + item.id);
const tab = (page, name) => page.getByRole("tab", { name: new RegExp("^" + name + ",") });

async function checkReview(browser) {
  const page = await browser.newPage({
    viewport: { width: 390, height: 780 },
    isMobile: true,
    hasTouch: true,
    reducedMotion: "reduce",
    ignoreHTTPSErrors: true,
  });
  const requests = [];
  page.on("request", request => requests.push(new URL(request.url())));
  page.setDefaultTimeout(8000);
  await page.goto(fixture.openLaunch);
  await card(page, fixture.active).locator("summary[aria-current=true]").waitFor();
  assert.equal(await tab(page, "Tasks").getAttribute("aria-selected"), "true");
  assert.equal(new URL(page.url()).hash, "");
  // On a phone the return link lives in the header menu.
  await page.getByRole("button", { name: "Menu" }).tap();
  assert.equal(await page.getByRole("link", { name: "Return to host" }).getAttribute("href"), fixture.origin + "/app");
  await page.keyboard.press("Escape");
  assert.deepEqual(await page.locator("#desktop-nav [data-role]").evaluateAll(rows => rows.map(row => row.dataset.role)),
    [fixture.parent, fixture.child, fixture.sibling, fixture.solo].map(board => String(board.id)));
  assert.equal(await page.locator("#desktop-nav .rail-context").textContent(), "Parent title");
  assert.equal(await page.locator("#desktop-nav .rail-group + button .row-name").textContent(), "Solo title");
  await card(page, fixture.active).getByText("External · Waiting on review", { exact: true }).waitFor();
  await card(page, fixture.active).getByText("Two checks passed", { exact: true }).waitFor();
  await card(page, fixture.active).getByRole("link", { name: "https://example.test/pull/2" }).waitFor();
  await page.getByText("Ready to release", { exact: true }).first().waitFor();
  assert.equal(await card(page, fixture.active).getByRole("button").count(), 0);
  assert.equal(requests.some(url => url.searchParams.get("include_closed") === "true"), false);

  await page.locator("#drawer-trigger").tap();
  await page.locator("#phone-nav").getByRole("button", { name: /^Sibling title,/ }).tap();
  for (const width of [360, 390]) {
    await page.setViewportSize({ width, height: 780 });
    const strip = page.getByRole("tablist");
    assert(await strip.evaluate(node => {
      const bounds = node.getBoundingClientRect();
      return node.scrollWidth === node.clientWidth && [...node.querySelectorAll("[role=tab]")].every(tab => {
        const rect = tab.getBoundingClientRect();
        return rect.left >= bounds.left && rect.right <= bounds.right && rect.top < bounds.top + 8;
      });
    }));
    for (const name of ["Decisions", "FYIs", "Actions", "Todos", "Tasks"]) {
      assert.equal(await tab(page, name).getAttribute("aria-label"), name + ", 12 open");
    }
  }
  await page.locator("#drawer-trigger").tap();
  await page.locator("#phone-nav").getByRole("button", { name: /^Child title,/ }).tap();
  await tab(page, "Actions").tap();
  await card(page, fixture.action).locator("textarea").fill("Check the pilot first.");
  assert.equal(await page.locator("#submit").textContent(), "Submit (1)⌘↵");
  await tab(page, "Tasks").tap();
  await page.getByRole("button", { name: "Show finished" }).tap();
  await card(page, fixture.closed).getByText("Dropped", { exact: true }).waitFor();
  await card(page, fixture.closed).locator("summary").tap();
  await card(page, fixture.closed).getByText(/Superseded by the pilot/).waitFor();
  await page.getByRole("button", { name: "Show finished" }).tap();
  await card(page, fixture.closed).waitFor({ state: "detached" });

  await page.evaluate(launch => {
    window.sameReviewDocument = true;
    location.hash = new URL(launch).hash;
  }, fixture.finishedLaunch);
  const finished = card(page, fixture.closed);
  await finished.locator("summary[aria-current=true]").waitFor();
  assert(await page.evaluate(() => window.sameReviewDocument));
  assert.equal(await finished.getAttribute("open"), "");
  assert.equal(await finished.locator("summary").evaluate(summary => document.activeElement === summary), true);
  assert.equal(await page.locator("#tally").textContent(), "1 queued · 3 boards");
  await page.locator("#submit").tap();
  await page.getByText("Answers sent", { exact: true }).waitFor();
  await tab(page, "Actions").tap();
  const work = card(page, fixture.action);
  await work.getByRole("heading", { name: "Monitor rollout" }).waitFor();
  await work.getByRole("button", { name: "Done", exact: true }).tap();
  await work.locator(".fold-check").waitFor();
  await page.locator("body:not([data-answering])").waitFor();
  await work.locator(".fold-subject").tap();
  const ready = await page.request.patch(fixture.upstream + "/api/v1/items/" + fixture.action.id, {
    headers: { Authorization: "Bearer " + fixture.admin },
    data: { expected_revision: fixture.action.revision, fields: { trigger_pending: false } },
  });
  assert.equal(ready.status(), 200);
  assert.equal((await ready.json()).revision, fixture.action.revision);
  await work.getByText("Ready", { exact: true }).waitFor();
  assert.equal(await work.getByRole("button", { name: "Done", exact: true }).getAttribute("aria-pressed"), "true");
  assert.equal(await page.locator("#submit").isEnabled(), true);
  const responsePath = "/api/v1/boards/" + fixture.child.id + "/responses";
  // Resolve concurrently after the browser freezes its closure, but before
  // the service processes that browser request.
  await page.route("**" + responsePath, async route => {
    const closed = await page.request.post(fixture.upstream + responsePath, {
      headers: { Authorization: "Bearer " + fixture.admin },
      data: { actions: [{ action: "done", item_id: fixture.action.id, expected_revision: fixture.action.revision, action_id: "concurrent-completion" }] },
    });
    assert.equal(closed.status(), 200);
    assert.equal((await closed.json()).results[0].receipt.item.terminal, true);
    await route.continue();
  });
  await page.locator("#submit").tap();
  await page.getByText("Answers sent", { exact: true }).waitFor();
  await work.waitFor({ state: "detached" });
  const parentRow = page.locator(`#desktop-nav [data-role="${fixture.parent.id}"]`);
  const childRow = page.locator(`#desktop-nav button[data-role="${fixture.child.id}"]`);
  assert.equal(await childRow.locator(".row-branch").count(), 1);
  const hidden = await page.request.patch(fixture.upstream + "/api/v1/boards/" + fixture.parent.id, {
    headers: { Authorization: "Bearer " + fixture.admin },
    data: { hidden: true },
  });
  assert.equal(hidden.status(), 200);
  const parentItems = "/api/v1/boards/" + fixture.parent.id + "/items";
  assert.equal(await page.evaluate(async path => (await fetch(path)).status, parentItems), 403);
  await parentRow.waitFor({ state: "detached" });
  assert.equal(await childRow.locator(".row-branch").count(), 0);
  assert.equal(await childRow.locator(".row-counts .decision").textContent(), "1");
  await tab(page, "Decisions").tap();
  await page.getByRole("heading", { name: "Choose a rollout" }).waitFor();
  assert(requests.every(url => url.origin === fixture.origin));
}

(async () => {
  const browser = await chromium.launch({
    executablePath: fixture.executablePath || undefined,
    args: ["--host-resolver-rules=MAP review.example.test 127.0.0.1"],
  });
  try { await checkReview(browser); }
  finally { await browser.close(); }
})().catch(error => {
  process.stderr.write(error.stack + "\n");
  process.exitCode = 1;
});
