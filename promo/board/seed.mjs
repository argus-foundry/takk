// Starts a throwaway Takk server on a fresh data dir and seeds a DEMO board.
// Library: import { startDemo } ; CLI: `node seed.mjs` keeps it up until Ctrl-C and prints the launch URL.
import { spawn, execFileSync } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";

const PROMO = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const BIN = process.env.TAKK_BIN ? path.resolve(process.env.TAKK_BIN) : path.join(PROMO, "takk"); // `make build`, then TAKK_BIN=bin/takk

const freePort = () => new Promise((res, rej) => {
  const s = net.createServer(); s.listen(0, "127.0.0.1", () => { const p = s.address().port; s.close(() => res(p)); }); s.on("error", rej);
});

export async function startDemo({ theme } = {}) {
  const root = path.join(PROMO, "run");               // fresh every run: never touches real data
  fs.rmSync(root, { recursive: true, force: true });
  const project = path.join(root, "proj"), data = path.join(root, "data");
  fs.mkdirSync(project, { recursive: true });
  const port = await freePort();
  const env = { PATH: process.env.PATH, HOME: root, XDG_CONFIG_HOME: root, TAKK_DATA_DIR: data, TAKK_PORT: String(port) };
  const cli = (token, ...a) => execFileSync(BIN, a, { cwd: project, env: token ? { ...env, TAKK_TOKEN: token } : env, timeout: 15000 }).toString().trim();
  cli("", "init");
  const agent = fs.readFileSync(path.join(data, "tokens", fs.readdirSync(path.join(data, "tokens")).find(f => f.endsWith(".token"))), "utf8").trim();
  const human = cli("", "token", "create", "-role", "human", "reviewer");
  if (theme) { // a built-in theme id such as prism or sparse; config.toml lives in the data dir
    const cfg = path.join(data, "config.toml");
    const old = fs.existsSync(cfg) ? fs.readFileSync(cfg, "utf8").replace(/^theme\s*=.*\n?/m, "") : "";
    fs.writeFileSync(cfg, `theme = "${theme}"\n` + old);
  }
  const admin = cli("", "token", "create", "-role", "administrator", "admin");

  const log = path.join(root, "server.log");
  const out = fs.openSync(log, "w");
  const child = spawn(BIN, ["serve"], { cwd: project, env, stdio: ["ignore", out, out] });
  const origin = `http://127.0.0.1:${port}`;
  const stop = () => { try { child.kill("SIGTERM"); } catch {} setTimeout(() => { try { child.kill("SIGKILL"); } catch {} }, 3000).unref(); };
  try {
    const deadline = Date.now() + 10000;
    for (;;) {
      if (child.exitCode !== null) throw new Error("takk server exited: " + fs.readFileSync(log, "utf8").slice(0, 300));
      if (fs.readFileSync(log, "utf8").includes("Listening on " + origin)) break;
      if (Date.now() > deadline) throw new Error("takk server did not report readiness");
      await new Promise(r => setTimeout(r, 30));
    }
    const api = async (method, p, token, body, want) => {
      const r = await fetch(origin + p, { method, headers: { Authorization: "Bearer " + token, ...(body ? { "Content-Type": "application/json" } : {}) }, body: body ? JSON.stringify(body) : undefined });
      const t = await r.text();
      if (r.status !== want) throw new Error(`${method} ${p} ${JSON.stringify(body).slice(0,90)} -> ${r.status}: ${t.slice(0, 200)}`);
      return t ? JSON.parse(t) : null;
    };
    const first = await api("POST", "/api/v1/boards/resolve", agent, {}, 200);
    const mk = async (name, order) => {
      const b = await api("POST", "/api/v1/boards", admin, { name }, 201);
      await api("PATCH", `/api/v1/boards/${b.id}`, admin, { sort_order: order }, 200);
      return b;
    };
    const b1 = await mk("Checkout redesign", 0), b2 = await mk("Data migration", 10), b3 = await mk("Docs sweep", 20);
    const boards = [b1, b2, b3];
    for (const b of boards) await api("PUT", `/api/v1/boards/${b.id}/members/reviewer`, admin, { allowed: true }, 204);
    const post = (b, input) => api("POST", `/api/v1/boards/${b.id}/items`, admin, input, 201);
    const dec = (subject, body, a, b, rec, reason) => ({ kind: "decision", subject, body,
      fields: { options: { options: [a, b], recommended: rec, reason } } });
    const items = {};
    items.ship = await post(b1, dec("Ship the new checkout behind a flag?",
      "agent-1 finished the checkout rebuild and the tests pass. It can open the pull request now, or wait for a person to review the diff first.",
      { id: "flag", label: "Flag it, ship Friday", summary: "Merge behind a flag and turn it on for 10% of traffic.", upside: "Real traffic finds problems early.", downside: "Two code paths to carry for a week." },
      { id: "hold", label: "Hold for review", summary: "Wait for a full review before merging.", upside: "Nothing reaches users unchecked.", downside: "Slips the release by several days." },
      "flag", "Rollback is one switch, and the payment paths are covered by tests."));
    items.copy = await post(b1, dec("Which button copy for the pay step?", "agent-2 drafted two labels for the final button.",
      { id: "pay", label: "Pay now" }, { id: "place", label: "Place order" }, "place", "It matches the order summary above it."));
    items.fyi1 = await post(b1, { kind: "fyi", subject: "Checkout tests: 214 passed", body: "agent-1 ran the full suite on the checkout branch. No failures." });
    items.action1 = await post(b1, { kind: "action", subject: "Review the payment retry copy", body: "agent-3 needs a person to read the retry error text.", fields: { blocking: true } });
    items.mig = await post(b2, dec("Run the migration in one batch?", "agent-4 can copy all rows at once or in slices of 10,000.",
      { id: "slices", label: "Slices of 10,000" }, { id: "once", label: "One batch" }, "slices", "Shorter locks and an easy pause point."));
    items.action2 = await post(b2, { kind: "action", subject: "Confirm the backup exists", body: "A person confirms last night's backup finished.", fields: { blocking: false } });
    items.todo2 = await post(b3, { kind: "todo", subject: "Re-record the quickstart clip", body: "The clip shows the old menu." });

    const ticketRes = await api("POST", "/api/v1/human-tickets", human, { board_ids: boards.map(b => b.id) }, 201);
    const launch = `${origin}/decide#ticket=${encodeURIComponent(ticketRes.ticket)}&board=${b1.id}`;
    return { origin, launch, boards, items, tokens: { agent, human, admin }, api, post, stop, root };
  } catch (e) { stop(); throw e; }
}

if (import.meta.url === `file://${process.argv[1]}`) {
  startDemo().then(d => {
    console.log(JSON.stringify({ origin: d.origin, launch: d.launch, boards: d.boards.map(b => b.id) }));
    for (const s of ["SIGINT", "SIGTERM"]) process.on(s, () => { d.stop(); process.exit(0); });
    setInterval(() => {}, 1 << 30);
  }).catch(e => { console.error("seed failed: " + e.message); process.exit(1); });
}
