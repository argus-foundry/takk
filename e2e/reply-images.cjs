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
    const originals = [];
    // Chromium and WebKit encode opaque canvas PNGs at different byte sizes.
    const originalHeight = fixture.browser === "webkit" ? 735 : 850;
    for (const [width, height] of [[5000, originalHeight], [5000, 1800], [30, 30]]) {
      const uploaded = page.waitForResponse(response => response.request().method() === "PUT" &&
        response.url().includes(fixture.boardPath + "/items/" + fixture.item.id + "/reply-attachments/"), { timeout: 15000 });
      const original = await note.evaluate(async (textarea, [width, height]) => {
        const canvas = document.createElement("canvas");
        canvas.width = width;
        canvas.height = height;
        const ctx = canvas.getContext("2d", { alpha: false });
        const pixels = ctx.createImageData(width, height);
        for (let offset = 0; offset < pixels.data.length; offset += 65536) {
          crypto.getRandomValues(pixels.data.subarray(offset, offset + 65536));
        }
        for (let offset = 3; offset < pixels.data.length; offset += 4) pixels.data[offset] = 255;
        ctx.putImageData(pixels, 0, 0);
        const blob = await new Promise(resolve => canvas.toBlob(resolve, "image/png"));
        const clipboardData = new DataTransfer();
        clipboardData.items.add(new File([blob], "screenshot.png", { type: "image/png" }));
        textarea.dispatchEvent(new ClipboardEvent("paste", { clipboardData, bubbles: true, cancelable: true }));
        return {size: blob.size, digest: Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", await blob.arrayBuffer())))};
      }, [width, height]);
      originals.push(original);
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
    const { principal_id, action_id, attachments } = results[0].receipt;
    assert.equal(attachments.length, 3);
    const mib = 1024 * 1024;
    assert.ok(originals[0].size >= 12 * mib && originals[0].size < 13 * mib,
      `expected a 12 MiB PNG, got ${originals[0].size} bytes`);
    assert.ok(originals[1].size > 25 * mib, `fallback input was ${originals[1].size} bytes`);
    assert.ok(attachments[1].size <= 25 * mib);
    assert.ok(["image/webp", "image/jpeg"].includes(attachments[1].media_type));
    assert.equal(attachments[0].size, originals[0].size);
    assert.equal(attachments[0].media_type, "image/png");
    const humanImage = await page.evaluate(async url => {
      const response = await fetch(url);
      const blob = await response.blob();
      const bitmap = await createImageBitmap(blob);
      return {
        status: response.status, width: bitmap.width,
        digest: Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", await blob.arrayBuffer()))),
      };
    }, fixture.boardPath + `/receipts/${principal_id}/${action_id}/attachments/${attachments[0].id}`);
    assert.deepEqual(humanImage, {status: 200, width: 5000, digest: originals[0].digest});
    assert.equal(storageWarnings.length, fixture.storage === "available" ? 0 : 1);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
