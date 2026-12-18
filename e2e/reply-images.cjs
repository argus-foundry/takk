const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium, webkit } = require("playwright");

async function main() {
  const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
  const browser = fixture.browser === "webkit"
    ? await webkit.launch()
    : await chromium.launch({ executablePath: fixture.executablePath || undefined });
  try {
    const page = await browser.newPage();
    const storageWarnings = [];
    page.on("console", message => {
      if (message.type() === "warning" && message.text().startsWith("Could not persist Decide draft images")) {
        storageWarnings.push(message.text());
      }
    });
    if (fixture.storage !== "available") {
      await page.addInitScript(storage => {
        if (storage === "open-fails") {
          IDBFactory.prototype.open = () => {
            throw new DOMException("Unable to open database file on disk", "UnknownError");
          };
        } else {
          const put = IDBObjectStore.prototype.put;
          IDBObjectStore.prototype.put = function (...args) {
            const request = put.apply(this, args);
            this.transaction.abort();
            return request;
          };
        }
      }, fixture.storage);
    }
    await page.goto(fixture.launch);
    const note = page.locator("#note-" + fixture.item.id);
    await note.focus();
    for (const edge of [1450, 20, 30]) {
      const uploaded = page.waitForResponse(response => response.request().method() === "PUT" &&
        response.url().includes(fixture.boardPath + "/items/" + fixture.item.id + "/reply-attachments/"), { timeout: 5000 });
      const bytes = await note.evaluate(async (textarea, edge) => {
        const canvas = document.createElement("canvas");
        canvas.width = canvas.height = edge;
        const ctx = canvas.getContext("2d");
        const pixels = ctx.createImageData(edge, edge);
        for (let offset = 0; offset < pixels.data.length; offset += 65536) {
          crypto.getRandomValues(pixels.data.subarray(offset, offset + 65536));
        }
        for (let offset = 3; offset < pixels.data.length; offset += 4) pixels.data[offset] = 255;
        ctx.putImageData(pixels, 0, 0);
        const blob = await new Promise(resolve => canvas.toBlob(resolve, "image/png"));
        const clipboardData = new DataTransfer();
        clipboardData.items.add(new File([blob], "screenshot.png", { type: "image/png" }));
        textarea.dispatchEvent(new ClipboardEvent("paste", { clipboardData, bubbles: true, cancelable: true }));
        return blob.size;
      }, edge);
      if (edge === 1450) assert.ok(bytes >= 6 * 1024 * 1024, `expected a 6 MiB PNG, got ${bytes} bytes`);
      assert.equal((await uploaded).status(), 204);
    }
    if (fixture.storage === "available") {
      await page.reload();
      await page.locator("#decision-" + fixture.item.id + ".collapsed").click();
    }
    const previews = page.locator(".reply-images img");
    await previews.nth(2).waitFor({ state: "visible" });
    const submitted = page.waitForResponse(response => response.request().method() === "POST" &&
      response.url().endsWith(fixture.boardPath + "/responses"));
    await page.locator("#submit").click();
    const { results } = await (await submitted).json();
    assert.equal(results[0].outcome, "commented");
    assert.equal(storageWarnings.length, fixture.storage === "available" ? 0 : 1);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
