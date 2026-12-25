const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright");

async function main() {
  const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
  const { accepted, admin, agent, custom, launch, responsePath, stale } = fixture;
  const browser = await chromium.launch({
    executablePath: fixture.executablePath || undefined,
    timeout: 10_000,
  });
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(5_000);
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    const card = item => page.locator("#decision-" + item.id);
    const button = name => page.getByRole("button", { name, exact: true });
    const tab = name => page.getByRole("tab", { name });

    const rootLaunch = new URL(launch);
    rootLaunch.pathname = "/";
    await page.goto(rootLaunch.href);
    await card(stale).waitFor();
    assert.equal(new URL(page.url()).pathname, "/decide");
    assert.equal(new URL(page.url()).hash, "", "ticket URL fragment should be cleared");

    const nested = card(stale).locator(".situation ul ul li");
    const sketch = nested.getByRole("link", { name: "App installs per location per month", exact: true });
    assert.equal(await nested.textContent(), "App installs per location per month, 1.0b");
    assert.equal(await nested.getByRole("link").count(), 1);
    assert.equal(await sketch.getAttribute("href"), "https://sketch.thanx.com/frames/app-installs-per-location-per-month?tab=review&variant=main&v=1.0b");
    assert.equal(await sketch.getAttribute("target"), "_blank");
    assert.equal(await sketch.getAttribute("rel"), "noopener noreferrer");

    const guide = card(stale).locator(".opt strong").getByRole("link", { name: "Rollout guide" });
    const guideURL = "https://example.test/rollout(v2)";
    assert.equal(await guide.getAttribute("href"), guideURL);
    await page.context().route(url => url.href === guideURL, route => route.fulfill({ body: "Rollout guide" }));
    const [popup] = await Promise.all([page.waitForEvent("popup"), guide.click()]);
    await popup.waitForURL(guideURL);
    assert.equal(await card(stale).getByRole("radio", { name: "Gradual" }).isChecked(), false);
    await popup.close();

    await tab(/Other/).click();
    await card(custom).getByText("Review required", { exact: true }).waitFor();
    assert.equal(await card(custom).locator("strong").textContent(), "Review required");
    assert.match(await card(custom).textContent(), /<img src=x onerror=alert\(1\)>/);
    assert.equal(await card(custom).locator("img, a[href^='javascript:']").count(), 0);
    await card(custom).getByRole("button", { name: "confirm", exact: true }).click();
    const evidence = await page.request.patch(new URL("/api/v1/items/" + custom.id, launch).href, {
      headers: { Authorization: "Bearer " + admin, Cookie: "" },
      data: { expected_revision: custom.revision, expected_generation: 0, integration_only_update: true,
        fields: { evidence: "Fresh evidence" } },
    });
    assert.equal(evidence.status(), 200);
    await card(custom).getByText("Fresh evidence", { exact: true }).waitFor();
    assert.equal(await card(custom).getByRole("button", { name: "confirm", exact: true }).getAttribute("aria-pressed"), "true");
    await card(custom).getByRole("button", { name: "Clear queued response", exact: true }).click();

    await tab(/Decisions, 2 open/).click();
    const acceptedNote = "Ship slowly. See [rollout notes](https://example.test/notes).";
    for (const item of [stale, accepted]) {
      await card(item).getByRole("textbox", { name: /General comment/ }).fill(item === stale ? "Keep this draft." : acceptedNote);
      await card(item).locator(".opt", { hasText: "Gradual" }).click();
      await card(item).locator(".fold-check").waitFor();
      await page.locator("body:not([data-answering])").waitFor();
    }
    await button("Review queued").click();
    await page.getByRole("heading", { name: "Queued responses" }).waitFor();
    await page.getByText(/Answers you.ve chosen but not sent yet/).waitFor();
    assert.equal(await page.locator(".receipt").getByRole("link", { name: "rollout notes" }).getAttribute("href"), "https://example.test/notes");
    await button("← Keep reviewing boards").click();

    const submissions = [];
    const serverResponses = [];
    await page.route("**" + responsePath, async route => {
      submissions.push(route.request().postDataJSON());
      if (submissions.length === 1) {
        // Change the revision after the browser freezes its draft, then let
        // the server commit the batch before dropping the browser's response.
        const edit = await page.request.patch(new URL("/api/v1/items/" + stale.id, launch).href, {
          headers: { Authorization: "Bearer " + agent, Cookie: "" },
          data: { expected_revision: stale.revision, subject: "Edited during submission" },
        });
        assert.equal(edit.status(), 200);
      }
      const response = await route.fetch();
      assert.equal(response.status(), 200);
      serverResponses.push(await response.json());
      if (submissions.length === 1) await route.abort("failed");
      else await route.fulfill({ response });
    });

    await button("Submit").click();
    await page.locator(".toast").getByText("0 sent · 2 needs another look").waitFor();
    await page.reload();
    await card(stale).getByText(/unconfirmed|failed to fetch/i).waitFor();
    await button("Submit").click();
    await card(stale).getByText(/Item changed/).waitFor();
    assert.equal(await card(stale).getByRole("textbox", { name: /General comment/ }).inputValue(), "Keep this draft.");
    assert.equal(submissions.length, 2);
    assert.equal(submissions[0].actions.length, 2);
    assert.equal(submissions[0].actions.find(action => action.item_id === accepted.id).note, acceptedNote);
    assert.deepEqual(submissions[1], submissions[0], "retry must reuse the frozen payload");
    const resultFor = (response, item) => response.results.find(result => result.item_id === item.id);
    assert.equal(resultFor(serverResponses[1], stale).outcome, "conflict");
    const originalReceipt = resultFor(serverResponses[0], accepted).receipt;
    assert.deepEqual(resultFor(serverResponses[1], accepted).receipt, originalReceipt);
    await page.getByRole("button", { name: "Board actions" }).click();
    await page.getByRole("menuitem", { name: "Show history" }).click();
    assert.equal(await card(accepted).getByRole("link", { name: "rollout notes" }).getAttribute("href"), "https://example.test/notes");
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
