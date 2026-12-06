// Copies the promo source from a working folder into promo/ and makes it portable:
// no personal paths, TAKK_BIN for the binary and a theme option on the demo seed.
// It never copies out/, run/, node_modules/ or the takk binary.
//
//   node promo/import.mjs /path/to/takk-promo
//
// Exits non-zero with a one-line reason if the source is missing a file or a patch anchor moved.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const SRC = path.resolve(process.argv[2] || "");
const fail = msg => { console.error("import failed: " + msg); process.exit(1); };
if (!process.argv[2] || !fs.existsSync(path.join(SRC, "timeline.json"))) fail(`expected a promo folder with timeline.json, got ${SRC}`);

const DIRS = ["story", "board", "audio"], FILES = ["assemble.sh", "build-story.sh", "timeline.json"];
const SKIP = new Set(["out", "run", "node_modules", "takk", ".DS_Store"]);
for (const d of DIRS) {
  fs.rmSync(path.join(HERE, d), { recursive: true, force: true });
  fs.cpSync(path.join(SRC, d), path.join(HERE, d), { recursive: true, filter: f => !SKIP.has(path.basename(f)) });
}
for (const f of FILES) fs.copyFileSync(path.join(SRC, f), path.join(HERE, f));

const patch = (file, pairs) => {
  const p = path.join(HERE, file);
  let s = fs.readFileSync(p, "utf8");
  for (const [from, to] of pairs) {
    if (s.includes(to) && !s.includes(from)) continue; // already portable upstream
    if (!s.includes(from)) fail(`${file}: anchor not found: ${from.slice(0, 70)}`);
    s = s.split(from).join(to);
  }
  fs.writeFileSync(p, s);
};

patch("board/seed.mjs", [
  ['const BIN = path.join(PROMO, "takk");',
   'const BIN = process.env.TAKK_BIN ? path.resolve(process.env.TAKK_BIN) : path.join(PROMO, "takk"); // `make build`, then TAKK_BIN=bin/takk'],
  ["export async function startDemo() {", "export async function startDemo({ theme } = {}) {"],
  ['  const human = cli("", "token", "create", "-role", "human", "reviewer");\n',
   '  const human = cli("", "token", "create", "-role", "human", "reviewer");\n' +
   '  if (theme) { // a built-in theme id such as prism or sparse; config.toml lives in the data dir\n' +
   '    const cfg = path.join(data, "config.toml");\n' +
   '    const old = fs.existsSync(cfg) ? fs.readFileSync(cfg, "utf8").replace(/^theme\\s*=.*\\n?/m, "") : "";\n' +
   '    fs.writeFileSync(cfg, `theme = "${theme}"\\n` + old);\n' +
   '  }\n'],
]);

// Replace any absolute home path to a node_modules folder with NODE_PATH.
const HOME_MODULES = /\/Users\/[^/\s"']+\/[^\s"']*node_modules/g;
for (const file of ["board/run.sh", "board/capture.mjs", "board/README.md", "build-story.sh", "assemble.sh"]) {
  const p = path.join(HERE, file);
  if (!fs.existsSync(p)) continue;
  let s = fs.readFileSync(p, "utf8");
  s = s.replace(/export NODE_PATH=\$\{NODE_PATH:-\/Users\/[^}]*\}/g, ': "${NODE_PATH:?set NODE_PATH to a node_modules folder that has playwright}"\nexport NODE_PATH');
  s = s.replace(/process\.env\.NODE_PATH\?\.split\(":"\)\[0\] \|\| "\/Users\/[^"]*"/g, 'process.env.NODE_PATH?.split(":")[0] || "node_modules"');
  s = s.replace(HOME_MODULES, "/path/to/node_modules");
  s = s.replace(/^NODE_PATH=\/path\/to\/node_modules board\/run\.sh$/m, "TAKK_BIN=../bin/takk NODE_PATH=/path/to/node_modules board/run.sh");
  s = s.replace("from `promo/takk` on a free port", "from `$TAKK_BIN` (or `promo/takk`) on a free port");
  fs.writeFileSync(p, s);
}

// Nothing personal may remain.
const leftovers = [];
const walk = d => { for (const e of fs.readdirSync(d, { withFileTypes: true })) {
  const p = path.join(d, e.name);
  if (e.isDirectory()) { if (!SKIP.has(e.name) && e.name !== "screenshots") walk(p); continue; }
  if (/\/Users\/|Library\/Application Support/.test(fs.readFileSync(p, "utf8"))) leftovers.push(path.relative(HERE, p));
} };
walk(HERE);
if (leftovers.length) fail("personal paths remain in " + leftovers.join(", "));
console.log(`imported ${DIRS.join(", ")} and ${FILES.join(", ")} from ${SRC}`);
