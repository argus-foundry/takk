const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const fixture = JSON.parse(fs.readFileSync(0, "utf8"));
const button = (scope, name) => scope.getByRole("button", { name, exact: typeof name === "string" });
const card = (page, item) => page.locator("#decision-" + item.id);
const tab = (page, name) => page.getByRole("tab", { name: new RegExp("^" + name + ",") });
const receipt = (page, item) => card(page, item).locator(".fold-check");
const settled = page => page.locator("body:not([data-answering])").waitFor();

async function screenshot(page, name) {
  if (!fixture.screenshots) return;
  fs.mkdirSync(fixture.screenshots, { recursive: true });
  await page.screenshot({ path: path.join(fixture.screenshots, name + ".png"), animations: "disabled" });
}

async function readableBlocking(page) {
  const colors = await card(page, fixture.blocking).getByText("Blocking", { exact: true }).evaluate(node => {
    const style = getComputedStyle(node);
    return [style.color, style.backgroundColor].map(color => color.match(/[\d.]+/g).map(Number));
  });
  const luminance = rgb => rgb.slice(0, 3).map(c => c / 255)
    .map(c => c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
    .reduce((sum, c, n) => sum + c * [0.2126, 0.7152, 0.0722][n], 0);
  assert.equal(colors[0][3] ?? 1, 1);
  const [low, high] = colors.map(luminance).sort((a, b) => a - b);
  assert((high + 0.05) / (low + 0.05) >= 4.5);
}

async function tabsFit(page) {
  const strip = page.getByRole("tablist", { name: "Board items" });
  assert.equal(await strip.getByRole("tab").count(), 4);
  assert.equal(await tab(page, "Tasks").count(), 0);
  for (const name of ["Decisions", "FYIs", "Actions", "Todos"]) {
    await tab(page, name).tap();
    assert.equal(await tab(page, name).getAttribute("aria-selected"), "true");
    assert(await strip.evaluate(node => {
      const bounds = node.getBoundingClientRect();
      return node.scrollWidth === node.clientWidth && [...node.querySelectorAll("[role=tab] > span")].every(span => {
        const rect = span.getBoundingClientRect();
        return rect.width === 0 || (rect.left >= bounds.left && rect.right <= bounds.right);
      });
    }));
  }
}

async function desktop(page) {
  await page.goto(fixture.desktopLaunch);
  await card(page, fixture.first).waitFor();
  assert.equal(await page.locator("#status").textContent(), "");
  assert.equal(await page.locator("html").evaluate(node => getComputedStyle(node).colorScheme), "dark");
  const rail = page.locator("#desktop-nav");
  const tally = page.locator("#tally");
  assert.equal(await rail.locator("button.rail-row").count(), 2);
  assert.equal(await tally.textContent(), "0 queued · 2 boards");
  const second = button(rail, /Customer login analytics/);
  assert.equal(await second.locator(".row-counts .seg").count(), 4);
  // Without host task boards, a task-like external key stays in the team hierarchy.
  assert.equal(await rail.locator(".rail-group").count(), 0);
  await second.click();
  await tab(page, "FYIs").click();
  await page.getByRole("heading", { name: "Second board update" }).waitFor();
  await page.keyboard.press("Control+ArrowUp");
  await card(page, fixture.update).waitFor();

  await tab(page, "Actions").click();
  await readableBlocking(page);
  await tab(page, "Decisions").click();
  await screenshot(page, "desktop");

  const editor = card(page, fixture.first).locator("textarea");
  await editor.fill("Keep my place");
  await editor.press("End");
  const posted = await page.request.post(new URL(fixture.boardPath + "/items", page.url()).href, {
    headers: { Authorization: "Bearer " + fixture.admin },
    data: { kind: "decision", subject: "An item arrived during editing" },
  });
  assert.equal(posted.status(), 201);
  await page.getByRole("heading", { name: "An item arrived during editing" }).waitFor();
  assert.equal(await editor.inputValue(), "Keep my place");
  assert(await editor.evaluate(node => node === document.activeElement && node.selectionStart === node.value.length));
  await editor.press("Escape");
  await page.keyboard.press("1");
  await receipt(page, fixture.first).waitFor();
  assert.equal(await tally.textContent(), "1 queued · 2 boards");
  await card(page, fixture.next).locator(".next-tag").waitFor();
  await settled(page);
  await page.keyboard.press("k");
  await receipt(page, fixture.first).waitFor();
  await page.keyboard.press("Enter");
  await editor.waitFor();
  await button(card(page, fixture.first), "Clear queued response").click();
  assert.equal(await tally.textContent(), "0 queued · 2 boards");

  const field = card(page, fixture.first).locator('[data-field="body"]');
  await field.focus();
  await field.press("Enter");
  await button(page.locator("#selection-toolbar"), "Delete").click();
  const submission = page.waitForResponse(response => response.url().endsWith("/responses"));
  await button(page, "Submit").click();
  const body = await (await submission).json();
  assert.equal(body.results[0].outcome, "commented");
  assert.equal(body.results[0].receipt.annotations[0].quote, "Choose a rollout plan.");
  await card(page, fixture.first).waitFor();
  await page.locator(".submit-note").getByText("Answers sent", { exact: true }).waitFor();
}

async function phone(page, launch, width) {
  await page.goto(launch);
  await card(page, fixture.first).waitFor();
  const boardName = await page.locator("#main h1").textContent();
  await page.locator("#drawer-trigger").tap();
  await button(page.locator("#phone-nav"), /Customer login analytics/).tap();
  for (const name of ["Decisions", "FYIs", "Actions", "Todos"]) {
    assert.equal(await tab(page, name).getAttribute("aria-label"), name + ", 12 open");
  }
  await tabsFit(page);
  await page.locator("#drawer-trigger").tap();
  await button(page.locator("#phone-nav"), new RegExp("^" + boardName + ",")).tap();
  await tabsFit(page);
  await tab(page, "Actions").tap();
  await readableBlocking(page);
  await button(page, "More queue actions").tap();
  const sheet = page.getByRole("dialog", { name: "Queue actions" });
  const show = button(sheet, "Show deferred (2)");
  await show.waitFor();
  assert(await show.evaluate(node => node === document.activeElement));
  await show.tap();
  await page.getByRole("heading", { name: "Parked action" }).waitFor();
  await button(page, "More queue actions").tap();
  await button(sheet, "Hide deferred").tap();
  assert.equal(await page.getByRole("heading", { name: "Parked action" }).count(), 0);
  assert(await button(page, "More queue actions").evaluate(node => node === document.activeElement));
  if (width === 360) return;

  await tab(page, "Decisions").tap();
  const field = card(page, fixture.first).locator('[data-field="body"]');
  await field.press("Enter");
  await button(page.locator("#selection-toolbar"), "Comment").tap();
  const annotations = page.getByRole("dialog", { name: "Annotations" });
  await annotations.getByRole("textbox", { name: "Comment" }).fill("A draft that has not been saved");
  assert.equal(await page.locator("#tally").textContent(), "0 queued · 2 boards");
  await button(annotations, "Close").tap();
  await tab(page, "Actions").tap();
  await button(card(page, fixture.blocking), "Done").tap();
  await receipt(page, fixture.blocking).waitFor();
  await card(page, fixture.action).locator(".next-tag").waitFor();
  await settled(page);
  await button(card(page, fixture.blocking), "Undo").tap();
  await button(card(page, fixture.blocking), "Done").waitFor();
  await tab(page, "Todos").tap();
  await button(card(page, fixture.todo), "Done").tap();
  await receipt(page, fixture.todo).waitFor();
  await settled(page);
  await tab(page, "FYIs").tap();
  await button(card(page, fixture.update), "Dismiss").tap();
  await receipt(page, fixture.update).waitFor();
  await settled(page);
  await tab(page, "Decisions").tap();
  await card(page, fixture.first).locator(".opt", { hasText: "Gradual" }).tap();
  await receipt(page, fixture.first).waitFor();
  await card(page, fixture.next).locator(".next-tag").waitFor();
  await settled(page);
  await button(page, "Submit (3)").waitFor();
  await screenshot(page, "phone");
  await button(page, "More queue actions").tap();
  await button(sheet, "Review queued").tap();
  await page.getByRole("heading", { name: "Queued responses" }).waitFor();
  await button(page, "← Keep reviewing boards").tap();
  await button(page, "Submit (3)").tap();
  await page.getByText("Nothing queued", { exact: true }).waitFor();
}

async function main() {
  const browser = await chromium.launch({ executablePath: fixture.executablePath || undefined, timeout: 10_000 });
  try {
    const errors = [], foreign = [];
    async function run(options, check) {
      const page = await browser.newPage(options);
      page.setDefaultTimeout(6000);
      page.on("pageerror", error => errors.push(error.message));
      page.on("request", request => {
        if (new URL(request.url()).origin !== new URL(fixture.desktopLaunch).origin) foreign.push(request.url());
      });
      await check(page);
      await page.close();
    }
    await run({ viewport: { width: 1440, height: 960 }, colorScheme: "light", reducedMotion: "reduce" }, desktop);
    await run({ viewport: { width: 360, height: 800 }, isMobile: true, hasTouch: true }, page => phone(page, fixture.narrowLaunch, 360));
    await run({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }, page => phone(page, fixture.phoneLaunch, 390));
    assert.deepEqual(errors, []);
    assert.deepEqual(foreign, []);
  } finally {
    await browser.close();
  }
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
