// Serves docs/ on loopback and checks the product site (index.html and changelog.html) at desktop and phone widths,
// in dark and light. Writes full-page screenshots to the output folder (default promo/out/site/)
// and exits non-zero with a one-line reason on a console error, a missing local asset or sideways scroll.
//
//   NODE_PATH=/path/to/node_modules node promo/screenshots/site-check.mjs [outdir]
import { createRequire } from "node:module";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const mods = path.resolve((process.env.NODE_PATH || "node_modules").split(":")[0]);
const { chromium } = require(path.join(mods, "playwright"));
const REPO = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const DOCS = path.join(REPO, "docs");
const OUT = path.resolve(process.argv[2] || path.join(REPO, "promo/out/site"));
fs.mkdirSync(OUT, { recursive: true });

const TYPES = { ".html": "text/html", ".css": "text/css", ".js": "text/javascript", ".svg": "image/svg+xml",
  ".webp": "image/webp", ".jpg": "image/jpeg", ".mp4": "video/mp4", ".md": "text/plain" };
const server = http.createServer((req, res) => {
  const url = decodeURIComponent(new URL(req.url, "http://x").pathname);
  const file = path.join(DOCS, url.endsWith("/") ? url + "index.html" : url);
  if (!file.startsWith(DOCS) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) { res.writeHead(404); return res.end(); }
  const stat = fs.statSync(file), type = TYPES[path.extname(file)] || "application/octet-stream";
  const range = /bytes=(\d+)-(\d*)/.exec(req.headers.range || "");
  if (range) {
    const start = +range[1], end = range[2] ? +range[2] : stat.size - 1;
    res.writeHead(206, { "Content-Type": type, "Content-Range": `bytes ${start}-${end}/${stat.size}`, "Accept-Ranges": "bytes", "Content-Length": end - start + 1 });
    return fs.createReadStream(file, { start, end }).pipe(res);
  }
  res.writeHead(200, { "Content-Type": type, "Content-Length": stat.size, "Accept-Ranges": "bytes" });
  fs.createReadStream(file).pipe(res);
});
await new Promise(r => server.listen(0, "127.0.0.1", r));
const origin = `http://127.0.0.1:${server.address().port}`;

// Links to rendered docs (*.html next to a *.md) only exist on GitHub Pages, where Jekyll renders the Markdown.
const rendered = href => href.endsWith(".html") && fs.existsSync(path.join(DOCS, href.replace(/\.html$/, ".md")));

const problems = [];
const browser = await chromium.launch();
try {
  for (const [label, viewport, scale] of [["desktop", { width: 1440, height: 900 }, 1], ["phone", { width: 390, height: 844 }, 2]]) {
    for (const [scheme, name] of ["dark", "light"].flatMap(s => [[s, "index"], [s, "changelog"]])) {
      const shot = name === "index" ? `${label}-${scheme}` : `${name}-${label}-${scheme}`;
      const page = await browser.newPage({ viewport, deviceScaleFactor: scale, colorScheme: scheme, reducedMotion: "reduce" });
      const failed = [];
      page.on("console", m => { if (m.type() === "error") failed.push("console: " + m.text()); });
      page.on("pageerror", e => failed.push("page error: " + e.message));
      page.on("response", r => { if (r.status() >= 400) failed.push(`${r.status()} ${r.url().replace(origin, "")}`); });
      await page.goto(origin + (name === "index" ? "/" : `/${name}.html`), { waitUntil: "load" });
      // Load every lazy image before the full-page shot.
      await page.evaluate(() => Promise.all([...document.images].map(i => { i.loading = "eager"; return i.decode().catch(() => {}); })));
      await page.waitForTimeout(300);
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      if (overflow > 0) failed.push(`scrolls sideways by ${overflow}px`);
      const missing = await page.evaluate(() => [...document.querySelectorAll("img")].filter(i => !i.naturalWidth).map(i => i.currentSrc || i.src));
      for (const m of missing) failed.push("image did not load: " + m);
      const hrefs = await page.evaluate(() => [...document.querySelectorAll("a[href]")].map(a => a.getAttribute("href")));
      for (const h of hrefs) {
        if (/^(https?:|#|mailto:)/.test(h) || rendered(h)) continue;
        if (!fs.existsSync(path.join(DOCS, h.split("#")[0]))) failed.push("broken link: " + h);
      }
      const video = await page.evaluate(() => { const v = document.querySelector("video"); return v && { autoplay: v.autoplay, controls: v.controls, poster: v.poster }; });
      if (name === "index" && (!video || video.autoplay || !video.controls || !video.poster)) failed.push("video must have controls and a poster and must not autoplay");
      await page.screenshot({ path: path.join(OUT, `${shot}.png`), fullPage: true });
      await page.screenshot({ path: path.join(OUT, `${shot}-top.png`) });
      for (const f of failed) problems.push(`${name} ${label}/${scheme}: ${f}`);
      await page.close();
    }
  }
} finally {
  await browser.close();
  server.close();
}
if (problems.length) { console.error("site check failed: " + problems.join("; ")); process.exit(1); }
console.log("site check passed; screenshots in " + OUT);
