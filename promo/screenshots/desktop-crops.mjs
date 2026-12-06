// Crops the Claude desktop app screenshots (Decide in the built-in browser pane beside a chat)
// for the product site and writes WebP files to docs/site/img/.
//
//   NODE_PATH=/path/to/node_modules node promo/screenshots/desktop-crops.mjs /path/to/screenshots
//
// The folder holds the 2576x1506 PNGs 17.png to 22.png. The chat column is rebuilt from
// rows that hold only the user's prompt, the agent's summary, the status band and the composer:
// tool-use summaries, failure notes and debug lines are dropped. The Decide pane is left as captured.
// Exits non-zero with a one-line reason on failure.
import { createRequire } from "node:module";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const sharp = require(path.join(path.resolve((process.env.NODE_PATH || "node_modules").split(":")[0]), "sharp"));
const REPO = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const OUT = path.join(REPO, "docs/site/img");
const SRC = process.argv[2];
const fail = msg => { console.error("desktop crops failed: " + msg); process.exit(1); };
if (!SRC || !fs.existsSync(path.join(SRC, "18.png"))) fail("pass the folder that holds 17.png to 22.png");

// Measured on the 2576x1506 captures: the window, and the x where the browser pane starts.
const WIN = { left: 78, top: 53, right: 2498, bottom: 1403 };
const PANE_X = { 17: 1498, 18: 1249, 19: 1899, 20: 1556, 21: 1556, 22: 1557 };
const PAGE_TOP = 181; // first row of the page under the browser's tab and address bars
// Chat rows to keep, in window coordinates of the capture: title bar, first reply and prompt;
// the agent's summary of the posted items; then the status band, composer and model line.
const KEEP = [[53, 350], [700, 1006], [1170, 1403]];
const EMPTY_ROW = 1150; // a chat row with nothing on it, stretched to fill the gap
const RADIUS = 22;

async function chatWithPane(name) {
  const file = path.join(SRC, name + ".png");
  const meta = await sharp(file).metadata();
  if (meta.width !== 2576 || meta.height !== 1506) fail(`${name}.png is ${meta.width}x${meta.height}, expected 2576x1506`);
  const W = WIN.right - WIN.left, H = WIN.bottom - WIN.top, chatW = PANE_X[name] - WIN.left;
  const piece = (y0, y1) => sharp(file).extract({ left: WIN.left, top: y0, width: chatW, height: y1 - y0 }).png().toBuffer();
  const layers = [{ input: await sharp(file).extract({ left: WIN.left, top: WIN.top, width: W, height: H }).png().toBuffer(), left: 0, top: 0 }];
  // Blank the chat column with an empty row, then lay the kept rows on top: the band and composer stay at the bottom.
  const blank = await sharp(file).extract({ left: WIN.left, top: EMPTY_ROW, width: chatW, height: 1 }).resize(chatW, H, { kernel: "nearest", fit: "fill" }).png().toBuffer();
  layers.push({ input: blank, left: 0, top: 0 });
  let y = 0;
  for (const [a, b] of KEEP.slice(0, -1)) { layers.push({ input: await piece(a, b), left: 0, top: y }); y += b - a; }
  const [la, lb] = KEEP.at(-1);
  layers.push({ input: await piece(la, lb), left: 0, top: H - (lb - la) });
  const mask = Buffer.from(`<svg width="${W}" height="${H}"><rect width="${W}" height="${H}" rx="${RADIUS}" ry="${RADIUS}"/></svg>`);
  layers.push({ input: mask, blend: "dest-in" });
  return sharp({ create: { width: W, height: H, channels: 4, background: { r: 0, g: 0, b: 0, alpha: 0 } } }).composite(layers).png().toBuffer();
}

async function pane(name) {
  const file = path.join(SRC, name + ".png");
  const left = PANE_X[name] + 1;
  return sharp(file).extract({ left, top: PAGE_TOP, width: WIN.right - 2 - left, height: WIN.bottom - 2 - PAGE_TOP }).png().toBuffer();
}

async function save(buf, name, width, height) {
  const file = path.join(OUT, name + ".webp");
  let img = sharp(buf).resize({ width, ...(height ? { height, fit: "cover", position: "top" } : {}) });
  await img.webp({ quality: 80, alphaQuality: 90 }).toFile(file);
  const size = fs.statSync(file).size;
  if (size > 400_000) fail(`${name}.webp is ${size} bytes, expected at most 400000`);
  const m = await sharp(file).metadata();
  console.log(`${name} ${m.width}x${m.height} ${size} bytes`);
}

try {
  fs.mkdirSync(OUT, { recursive: true });
  await save(await chatWithPane("18"), "desktop-pane-wide", 2200);
  await save(await chatWithPane("19"), "desktop-pane-narrow", 1600);
  // One board in four themes, as tiles of the same size.
  for (const [n, theme] of [["17", "prism"], ["20", "sparse"], ["21", "springtime"], ["22", "afterglow"]]) {
    await save(await pane(n), "theme-" + theme, 600, 720);
  }
} catch (e) {
  fail(e.message.split("\n")[0]);
}
