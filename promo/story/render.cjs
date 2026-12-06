// Usage: node story/render.cjs stills <outdir> t1 t2 ...   |   node story/render.cjs frames <outdir>
const { chromium } = require("playwright");
const fs = require("node:fs"), path = require("node:path");
const dir = __dirname, TL = JSON.parse(fs.readFileSync(path.join(dir, "..", "timeline.json"), "utf8"));
(async () => {
  const [mode, out, ...rest] = process.argv.slice(2);
  fs.mkdirSync(out, { recursive: true });
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 320, height: 180 }, deviceScaleFactor: 1 });
  const errors = []; page.on("pageerror", e => errors.push(e.message)); page.on("console", m => { if (m.type() === "error") errors.push(m.text()); });
  await page.addInitScript(tl => { window.TL = tl; }, TL);
  await page.goto("file://" + path.join(dir, "index.html"));
  await page.waitForFunction(() => window.ready === true);
  const grab = async g => { await page.evaluate(g => window.seek(g), g); if (errors.length) throw new Error("page error: " + errors[0]); const d = await page.evaluate(() => document.getElementById("c").toDataURL("image/png")); return Buffer.from(d.split(",")[1], "base64"); };
  if (mode === "stills") {
    let i = 0; for (const t of rest.map(Number)) fs.writeFileSync(path.join(out, `still_${String(i++).padStart(2, "0")}.png`), await grab(t));
  } else if (mode === "frames") {
    const ranges = [[0, 51.3], [86.5, 92.5]]; let n = 0;
    for (const [a, b] of ranges) for (let k = Math.round(a * 30); k < Math.round(b * 30); k++) {
      fs.writeFileSync(path.join(out, `frame_${String(k).padStart(5, "0")}.png`), await grab(k / 30)); n++;
      if (n % 300 === 0) console.log("frames", n);
    }
    console.log("done", n);
  }
  await browser.close();
  if (errors.length) { console.error("page errors:", errors.slice(0, 3)); process.exit(1); }
})().catch(e => { console.error("render failed:", e.message); process.exit(1); });
