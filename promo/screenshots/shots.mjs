// Screenshots of the real Decide page for the product site (docs/index.html).
// Seeds a throwaway demo server per theme (fake boards and agents only, never real data),
// drives it with Playwright and writes WebP files to docs/site/img/.
//
//   make build
//   TAKK_BIN=bin/takk NODE_PATH=/path/to/node_modules node promo/screenshots/shots.mjs
//
// NODE_PATH must hold playwright and sharp. Exits non-zero with a one-line reason on failure.
import { createRequire } from "node:module";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { startDemo } from "../board/seed.mjs";

const require = createRequire(import.meta.url);
const mods = (process.env.NODE_PATH || "node_modules").split(":")[0];
const { chromium } = require(path.join(path.resolve(mods), "playwright"));
const sharp = require(path.join(path.resolve(mods), "sharp"));
const REPO = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const OUT = path.join(REPO, "docs/site/img");
fs.mkdirSync(OUT, { recursive: true });

const save = async (buf, name, width) => {
  const file = path.join(OUT, name + ".webp");
  await sharp(buf).resize({ width, withoutEnlargement: true }).webp({ quality: 82 }).toFile(file);
  console.log(name, fs.statSync(file).size, "bytes");
};

async function open(browser, demo, viewport, scale, scheme) {
  const page = await browser.newPage({ viewport, deviceScaleFactor: scale, colorScheme: scheme, reducedMotion: "reduce", bypassCSP: true });
  await page.goto(demo.launch);
  await page.waitForSelector(`#decision-${demo.items.ship.id}`);
  await page.addStyleTag({ content: "#tip{display:none!important} *{caret-color:transparent!important}" });
  await page.waitForTimeout(700);
  return page;
}

async function run(theme, scheme, suffix) {
  const demo = await startDemo({ theme });
  const browser = await chromium.launch();
  try {
    // The review link is one-use, so one page does every shot and resizes between them.
    const page = await open(browser, demo, { width: 1440, height: 900 }, 2, scheme);
    const resize = async (width, height) => { await page.setViewportSize({ width, height }); await page.waitForTimeout(600); };

    // Decide on a desktop window, untouched.
    await save(await page.screenshot(), "decide-" + suffix, 2000);

    // Phone.
    await resize(390, 844);
    await save(await page.screenshot(), "phone-" + suffix, 780);

  } finally {
    await browser.close();
    demo.stop();
  }
}

try {
  await run("prism", "dark", "dark");
  await run("sparse", "light", "light");
} catch (e) {
  console.error("shots failed: " + e.message.split("\n")[0]);
  process.exit(1);
}
