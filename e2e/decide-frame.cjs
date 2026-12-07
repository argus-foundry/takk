const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));

// A host page at any address, framing the given URL.
async function host(page, address, source) {
  await page.route(address, route => route.fulfill({
    contentType: "text/html",
    body: '<!doctype html><iframe id="board" style="width:1200px;height:800px"></iframe>',
  }));
  await page.goto(address);
  await page.locator("#board").evaluate((node, source) => new Promise(done => {
    node.onload = done;
    node.src = source;
  }), source);
  return (await page.locator("#board").elementHandle()).contentFrame();
}

async function post(page, subject) {
  const posted = await page.request.post(fixture.origin + fixture.boardPath + "/items", {
    headers: { Authorization: "Bearer " + fixture.admin },
    data: { ...fixture.decision, subject },
  });
  assert.equal(posted.status(), 201);
  return posted.json();
}

async function pick(view, item) {
  const card = view.locator("#decision-" + item.id);
  await card.locator(".opt").first().click();
  await card.locator(".fold-check").waitFor();
  await view.locator("body:not([data-answering])").waitFor();
}

async function main() {
  const browser = await chromium.launch({ executablePath: fixture.executablePath || undefined, timeout: 10_000 });
  try {
    const errors = [];
    const open = async () => {
      const page = await browser.newPage({ reducedMotion: "reduce", viewport: { width: 1280, height: 900 } });
      page.setDefaultTimeout(6000);
      page.on("pageerror", error => errors.push(error.message));
      return page;
    };

    const first = await open();
    const items = [await post(first, "Control"), await post(first, "Meta")];
    const frame = await host(first, fixture.origin + "/host", fixture.framed);
    await frame.locator("#decision-" + items[0].id).waitFor();
    assert.equal(await frame.locator("#submit-close").isVisible(), false, "framed page offers Submit & close");
    assert.equal(await frame.locator("#submit").isVisible(), true);
    assert.equal(await frame.locator("#shortcuts").getByText("Submit & close").count(), 0);
    assert.equal(await frame.locator("#return-link a").getAttribute("target"), "_top");
    assert.equal(await frame.locator("#settings-link").getAttribute("target"), "_blank");

    for (const [item, key] of [[items[0], "Control+Shift+Enter"], [items[1], "Meta+Shift+Enter"]]) {
      await pick(frame, item);
      const submission = first.waitForResponse(response => response.url().endsWith("/responses"), { timeout: 3000 });
      await first.keyboard.press(key);
      assert.equal((await submission).status(), 200);
      await frame.locator("#tally").getByText(/^0 queued/).waitFor();
      assert.equal(await frame.locator(".confirmation").count(), 0, key + " left a closing confirmation");
      assert.equal(await frame.locator("#queue").count(), 1, key + " removed the board");
    }

    // The phone layout moves queue actions into a sheet.
    const narrow = await post(first, "Narrow");
    await first.locator("#board").evaluate(node => { node.style.width = "390px"; });
    await pick(frame, narrow);
    await frame.locator("#queue-more").click();
    assert.equal(await frame.locator("#queue-sheet #copy").isVisible(), true);
    assert.equal(await frame.locator("#submit-close").isVisible(), false);
    await first.keyboard.press("Escape");
    await first.locator("#board").evaluate(node => { node.style.width = "1200px"; });

    // The return link leaves the frame instead of nesting the host inside it.
    await frame.locator("#return-link a").click();
    await first.waitForURL(fixture.origin + "/host?returned");

    // Another origin, and any framer of Settings, are refused.
    const refused = async (address, source) => {
      const page = await open();
      const view = await host(page, address, source);
      assert.equal(await view.locator("#queue, #settings-link, main").count(), 0, source + " framed by " + address);
    };
    const elsewhere = fixture.origin.replace("127.0.0.1", "localhost");
    await refused(elsewhere + "/host", fixture.origin + "/decide");
    await refused(fixture.origin + "/host", fixture.origin + "/settings");

    // Standalone behaviour is unchanged.
    const page = await open();
    await page.goto(fixture.standalone);
    await page.locator("#return-link a").waitFor();
    assert.equal(await page.locator("#submit-close").isVisible(), true);
    assert.equal(await page.locator("#shortcuts").getByText("Submit & close").count(), 1);
    assert.equal(await page.locator("#return-link a").getAttribute("target"), null);
    assert.equal(await page.locator("#settings-link").getAttribute("target"), null);
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
