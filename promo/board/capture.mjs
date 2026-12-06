// Deterministic 1080p capture of the REAL Takk Decide UI with injected motion.
// Every frame is a pure function of t = k/30: overlay state is computed from t, the real
// CSS/WAAPI animations are paused and stepped (document.getAnimations()), and real DOM
// interactions (Playwright mouse/keyboard) fire when t crosses their scripted time.
//   NODE_PATH=/path/to/node_modules node board/capture.mjs [--frames=a-b] [--out=dir]
import { createRequire } from "node:module";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { startDemo } from "./seed.mjs";

const require = createRequire(import.meta.url);
const { chromium } = require(path.join(process.env.NODE_PATH?.split(":")[0] || "node_modules", "playwright"));
const PROMO = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const arg = (n, d) => (process.argv.find(a => a.startsWith("--" + n + "=")) || "").split("=")[1] ?? d;
const OUT = path.resolve(arg("out", path.join(PROMO, "out", "real")));
const K = 1.5;   // interaction slow-down factor (1 = original pace)
const FPS = 30, DURATION = 36.0, N = Math.round(FPS * DURATION);
const [FROM, TO] = arg("frames", `0-${N - 1}`).split("-").map(Number);

// ---------------------------------------------------------------- scripted interactions
// Each step: time advances by its own duration, so the whole story re-times by editing numbers here.
function buildScript(ids) {
  const acts = [], ev = [];            // acts: {t,type,...}; ev: events for real_events.json
  let t = 3.7;
  const at = (type, o = {}) => acts.push({ t, type, ...o });
  const move = (sel, dur) => { at("move", { sel, dur: dur * K }); t += dur * K; };
  const click = (ev_, note = "", folds = false) => { t += 0.06 * K; at("click"); if (ev_) ev.push({ t, type: ev_, note }); if (folds) ev.push({ t: t + 0.04, type: "fold", note: "answer folds into a receipt (real fold animation)" }); t += 0.14 * K; };
  const wait = d => { t += d * K; };
  const tab = name => ({ css: '[role=tab]', text: name });
  const btn = text => ({ css: "main button, #queue button", text });
  at("cursor_on");
  move({ css: `#decision-${ids.ship} .opt[data-choice="1"]`, fx: .5, fy: .35 }, 0.95); click("click", "pick the recommended option: Flag it, ship Friday", true); wait(0.5);
  move({ css: `#decision-${ids.ship}`, fx: .45, fy: .5 }, 0.4); click("click", "reopen the folded card to add a note"); wait(0.25);
  move({ css: `#note-${ids.ship}`, fx: .3, fy: .5 }, 0.3); click("click", "focus the note box");
  const NOTE = "double check for race conditions before you commit", NOTE_CPS = 36;   // typed faster than the old short note so the beat stays about the same length
  at("type", { sel: `#note-${ids.ship}`, text: NOTE, cps: NOTE_CPS / K }); ev.push({ t, type: "type_note", note: `${NOTE} (typed, ${NOTE_CPS} chars/s)` }); t += (NOTE.length / NOTE_CPS + 0.2) * K;
  at("key", { key: "Escape" }); ev.push({ t: t + 0.05, type: "fold", note: "note saved, card folds back with 'with note'" }); wait(0.4);
  move(btn("Take the recommendations"), 0.4); click("click", "take the recommendation for the second decision", true); wait(0.3);
  move(tab("FYIs"), 0.3); click("click", "tab: FYIs"); wait(0.12);
  move(btn("Dismiss"), 0.3); click("click", "dismiss the FYI (acknowledge it)", true); wait(0.35);
  move(tab("Actions"), 0.3); click("click", "tab: Actions"); wait(0.12);
  move(btn("Done"), 0.3); click("click", "action done", true); wait(0.35);
  move({ css: "#desktop-nav .rail-row", nth: 1, fx: .4 }, 0.4); click("click", "open the Data migration board"); wait(0.25);
  move(btn("Done"), 0.3); click("click", "second board: action done", true); wait(0.3);
  move(tab("Decisions"), 0.3); click("click", "tab: Decisions"); wait(0.12);
  move(btn("Take the recommendations"), 0.35); click("click", "take the recommendation on the second board", true); wait(0.3);
  move({ css: "#desktop-nav .rail-row", nth: 2, fx: .4 }, 0.4); click("click", "open the Docs sweep board"); wait(0.25);
  move(tab("Todos"), 0.3); click("click", "tab: Todos"); wait(0.12);
  move(btn("Done"), 0.3); click("click", "third board: todo done", true); wait(0.35);
  move({ css: "#review" }, 0.45); click("click", "Review queued"); wait(0.55);   // 0.3 shorter than before: pays back the longer note so submit and the agent log land where they did
  move({ css: "#submit" }, 0.4); at("submit"); click("submit", "Submit queued responses"); wait(0.3);
  return { acts, ev, tSubmit: ev.find(e => e.type === "submit").t };
}

// ---------------------------------------------------------------- page side (overlay + animation stepper)
const PAGE_CSS = `
#tip{display:none!important}
#fx{position:fixed;inset:0;z-index:2147483000;pointer-events:none;overflow:hidden;font-family:ui-monospace,SFMono-Regular,Menlo,monospace}
#fx .vig{position:absolute;inset:0;background:
  radial-gradient(ellipse 80% 78% at 50% 50%,transparent 58%,rgba(61,255,138,.075) 82%,rgba(61,255,138,.20) 100%),
  radial-gradient(ellipse 120% 90% at 50% 50%,transparent 60%,rgba(0,12,6,.55) 100%);mix-blend-mode:normal}
#fx .scan{position:absolute;inset:0;background:repeating-linear-gradient(0deg,rgba(61,255,138,.028) 0 1px,transparent 1px 4px);}
#fx .edge{position:absolute;inset:0;box-shadow:inset 0 0 120px 0 rgba(61,255,138,.0)}
#fx .cap{position:absolute;left:50%;bottom:112px;transform:translateX(-50%);padding:14px 30px;border-radius:14px;
  background:rgba(2,12,7,.78);border:1px solid rgba(61,255,138,.45);color:#d8ffe8;font:600 34px/1.2 ui-monospace,Menlo,monospace;letter-spacing:.01em;
  box-shadow:0 0 36px rgba(61,255,138,.22),inset 0 0 18px rgba(61,255,138,.08);white-space:nowrap;opacity:0;backdrop-filter:blur(6px)}
#fx .cap b{color:#3dff8a;font-weight:700;text-shadow:0 0 14px rgba(61,255,138,.7)}
#fx .cursor{position:absolute;left:0;top:0;width:34px;height:34px;opacity:0;filter:drop-shadow(0 2px 4px rgba(0,0,0,.55)) drop-shadow(0 0 10px rgba(61,255,138,.5))}
#fx .ripple{position:absolute;width:20px;height:20px;margin:-10px 0 0 -10px;border-radius:50%;border:3px solid #3dff8a;box-shadow:0 0 18px rgba(61,255,138,.6);opacity:0}
#fx .ring{position:absolute;border-radius:12px;border:2px solid;opacity:0}
#fx .term{position:absolute;right:44px;bottom:84px;width:680px;border-radius:14px;overflow:hidden;background:rgba(3,10,6,.94);border:1px solid rgba(61,255,138,.5);
  box-shadow:0 24px 70px rgba(0,0,0,.65),0 0 46px rgba(61,255,138,.22);opacity:0}
#fx .term .tb{height:38px;display:flex;align-items:center;gap:8px;padding:0 14px;background:#0a1a10;border-bottom:1px solid rgba(61,255,138,.25);color:#8fe8b2;font-size:14px}
#fx .term .tb i{width:12px;height:12px;border-radius:50%;background:#1d3a2a;display:inline-block}
#fx .term .tb i:first-child{background:#3a5a46}
#fx .term pre{margin:0;padding:18px 22px 22px;height:226px;color:#b7f5cc;font:500 19px/1.55 ui-monospace,SFMono-Regular,Menlo,monospace;white-space:pre-wrap;word-break:break-word}
#fx .term .g{color:#3dff8a}#fx .term .d{color:#5f8a73}
#fx .cur{display:inline-block;width:.62em;height:1.05em;background:#3dff8a;vertical-align:-.15em;margin-left:2px}
#fx .chip{position:absolute;left:0;top:0;padding:7px 14px;border-radius:999px;font:600 17px/1 ui-monospace,Menlo,monospace;white-space:nowrap;opacity:0;border:1px solid;background:rgba(3,14,8,.88);box-shadow:0 0 22px rgba(61,255,138,.35)}
#fx .clear{position:absolute;left:1166px;top:520px;transform:translateX(-50%);font:700 46px/1 ui-monospace,Menlo,monospace;color:#3dff8a;text-shadow:0 0 26px rgba(61,255,138,.75);letter-spacing:.02em;opacity:0;white-space:nowrap}
#fx .clear span{margin-right:10px}
#fx .black{position:absolute;inset:0;background:#000;opacity:0}
`;

const PAGE_FN = () => {
  const clamp = (x, a = 0, b = 1) => Math.min(b, Math.max(a, x));
  const easeOut = x => 1 - Math.pow(1 - x, 3);
  const easeBack = x => { const c1 = 1.9, c3 = c1 + 1; return 1 + c3 * Math.pow(x - 1, 3) + c1 * Math.pow(x - 1, 2); };
  const easeIO = x => x < .5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2;
  const $ = s => document.querySelector(s);
  const fx = document.createElement("div"); fx.id = "fx";
  fx.innerHTML = `<div class="scan"></div><div class="vig"></div><div class="edge"></div>
    <div class="cap"></div>
    <div class="term"><div class="tb"><i></i><i></i><i></i><span style="margin-left:10px">agent-1 · checkout-redesign</span></div><pre></pre></div>
    <svg class="cursor" viewBox="0 0 24 24"><path d="M3 2 L3 18.5 L7.6 14.6 L10.6 21.4 L13.4 20.2 L10.5 13.6 L16.6 13.2 Z" fill="#fff" stroke="#06140c" stroke-width="1.4" stroke-linejoin="round"/></svg>
    <div class="clear"><span>&#10003;</span> All clear</div><div class="black"></div>`;
  document.body.append(fx);
  const cap = fx.querySelector(".cap"), term = fx.querySelector(".term"), pre = term.querySelector("pre"),
    cur = fx.querySelector(".cursor"), black = fx.querySelector(".black"), edge = fx.querySelector(".edge");
  const ripples = [];
  const orig = new WeakMap(), born = new WeakMap();
  let introEls = null;

  // typed lines for the agent inset (times relative to the inset start)
  const LINES = [
    { at: 0.5, text: "$ takk wait --board checkout-redesign", cls: "d", cps: 60 },
    { at: 1.2, text: "waiting for answers...", cls: "d", cps: 50 },
    { at: 2.0, text: "answer received: Flag it, ship Friday (note: double check for race conditions before you commit)", cls: "g", cps: 70 },
    { at: 3.4, text: "continuing: opening PR...", cls: "", cps: 40 },
    { at: 4.3, text: "flag checkout_v2 at 10% of traffic", cls: "d", cps: 55 },
  ];
  function esc(s) { return s.replace(/&/g, "&amp;").replace(/</g, "&lt;"); }

  function intro(t) {
    if (!introEls) {
      introEls = {
        bar: [$(".bar")], rail: [...document.querySelectorAll("#desktop-nav .rail-row")],
        railHead: [$(".rail-heading"), $(".rail-legend")], lede: [$("#main .lede")], toolbar: [$("#main .toolbar")],
        cards: [...document.querySelectorAll("#main section.decision")], queue: [$("#queue")],
        segs: [...document.querySelectorAll("#desktop-nav .seg:not([data-tip=Decisions]):not([data-tip=FYIs]):not([data-tip=Actions]):not([data-tip=Todos])")],
        hero: [...document.querySelectorAll("#main .roll-value")],
      };
      for (const n of [...introEls.segs, ...introEls.hero]) orig.set(n, n.textContent);
    }
    const E = introEls;
    const slide = (els, d0, dur, fn) => els.forEach((el, i) => {
      if (!el) return;
      const u = clamp((t - d0 - i * (fn.stag || 0)) / dur);
      if (t > 3.6) { el.style.removeProperty("transform"); el.style.removeProperty("opacity"); return; }
      fn(el, u);
    });
    const fnBar = (el, u) => { el.style.opacity = easeOut(clamp(u * 2)); el.style.transform = `translateY(${(1 - easeBack(u)) * -60}px)`; };
    const fnRail = (el, u) => { el.style.opacity = easeOut(clamp(u * 1.6)); el.style.transform = `translateX(${(1 - easeBack(u)) * -90}px)`; };
    fnRail.stag = 0.2;
    const fnUp = (el, u) => { el.style.opacity = easeOut(clamp(u * 1.6)); el.style.transform = `translateY(${(1 - easeBack(u)) * 46}px) scale(${.965 + .035 * easeBack(u)})`; };
    fnUp.stag = 0.0;
    const fnCard = (el, u) => { el.style.opacity = easeOut(clamp(u * 1.6)); el.style.transform = `translateY(${(1 - easeBack(u)) * 70}px) scale(${.94 + .06 * easeBack(u)})`; };
    fnCard.stag = 0.32;
    slide(E.bar, 0.05, 0.6, fnBar);
    slide(E.railHead, 0.2, 0.5, fnUp);
    slide(E.rail, 0.35, 0.65, fnRail);
    slide(E.lede, 0.6, 0.7, fnUp);
    slide(E.toolbar, 0.95, 0.7, fnUp);
    slide(E.cards, 1.3, 0.75, fnCard);
    slide(E.queue, 1.2, 0.7, (el, u) => { el.style.opacity = easeOut(clamp(u * 2)); el.style.transform = `translateY(${(1 - easeBack(u)) * 70}px)`; });
    // counts tick up
    const tick = (n, i) => {
      if (t > 3.6) { if (orig.has(n)) { n.textContent = orig.get(n); orig.delete(n); } return; }
      if (!orig.has(n)) return;
      const real = +orig.get(n); if (Number.isNaN(real)) return;
      const u = easeOut(clamp((t - (1.05 + i * 0.05)) / 1.3));
      n.textContent = String(Math.round(real * u));
    };
    E.segs.forEach(tick); E.hero.forEach(tick);
    // kind coloured pulses where counts land
    const KC = { decision: "167,139,250", fyi: "34,211,238", action: "251,146,60", todo: "161,161,194" };
    E.segs.forEach((n, i) => {
      const kind = ["decision", "fyi", "action", "todo"].find(k => n.classList.contains(k)); if (!kind) return;
      const u = (t - (1.15 + (i % 4) * 0.12 + Math.floor(i / 4) * 0.15)) / 0.8;
      n.style.boxShadow = u > 0 && u < 1 ? `0 0 ${14 * (1 - u)}px ${5 * (1 - u)}px rgba(${KC[kind]},${.9 * (1 - u)})` : "";
      if (t > 3.6) n.style.boxShadow = "";
    });
  }

  function stepAnimations(k) {
    for (const a of document.getAnimations()) {
      const timing = a.effect?.getComputedTiming?.();
      if (timing && timing.iterations === Infinity) { a.pause(); a.currentTime = k * 1000 / 30; continue; }
      if (a.playState === "finished") continue;
      if (!born.has(a)) born.set(a, k);
      const ct = (k - born.get(a)) * 1000 / 30;
      if (timing && ct >= timing.endTime) { a.finish(); continue; }   // fires onfinish (removes flights, ripples...)
      a.pause(); a.currentTime = ct;
    }
  }

  function caption(t, T) {
    const caps = [{ s: 0.8, e: 3.55, html: "Questions land on <b>one board.</b>" }, { s: T.tInset - 0.1, e: T.tInset + 5.0, left: true, html: "Answers <b>wake the agents.</b>" }];
    let shown = false;
    for (const c of caps) {
      if (t >= c.s - 0.05 && t <= c.e + 0.05) {
        shown = true;
        if (cap.dataset.h !== c.html) { cap.innerHTML = c.html; cap.dataset.h = c.html; }
        const u = clamp((t - c.s) / 0.5), o = 1 - clamp((t - (c.e - 0.4)) / 0.4);
        cap.style.opacity = easeOut(u) * o;
        cap.style.left = c.left ? "470px" : "50%";
        cap.style.transform = `${c.left ? "" : "translateX(-50%) "}translateY(${(1 - easeBack(u)) * 26 + (1 - o) * 10}px)`;
      }
    }
    if (!shown) cap.style.opacity = 0;
  }

  function inset(t, t0) {
    const u = clamp((t - t0) / 0.7);
    const out = 1 - clamp((t - (t0 + 5.2)) / 0.5);
    term.style.opacity = u > 0 ? easeOut(clamp(u * 2)) * out : 0;
    term.style.transform = `translate(${(1 - easeBack(u)) * 120}px, ${(1 - easeBack(u)) * 40}px) scale(${.96 + .04 * easeBack(u)})`;
    if (u <= 0) return;
    const lt = t - t0; let html = ""; let last = -1;
    LINES.forEach((L, i) => { if (lt >= L.at) last = i; });
    LINES.forEach((L, i) => {
      if (lt < L.at) return;
      const n = Math.min(L.text.length, Math.floor((lt - L.at) * L.cps));
      html += `<span class="${L.cls}">${esc(L.text.slice(0, n))}</span>` + (i < LINES.length - 1 ? "\n" : "");
    });
    const blink = Math.floor(t * 2.2) % 2 === 0;
    html += blink ? '<span class="cur"></span>' : '<span class="cur" style="opacity:0"></span>';
    pre.innerHTML = html;
  }

  const CH = [["Flag it, ship Friday", "167,139,250"], ["Place order", "167,139,250"], ["Dismiss", "34,211,238"], ["Done", "251,146,60"], ["Slices of 10,000", "167,139,250"]]
    .map(([txt, rgb]) => { const c = document.createElement("div"); c.className = "chip"; c.textContent = txt; c.style.color = `rgb(${rgb})`; c.style.borderColor = `rgba(${rgb},.7)`; fx.insertBefore(c, cur); return c; });
  function sent(t, tSubmit) {
    CH.forEach((c, i) => {
      const u = (t - (tSubmit + 0.1 + i * 0.1)) / 0.85;
      if (u <= 0 || u >= 1) { c.style.opacity = 0; return; }
      const e = easeIO(u), x = 760 + i * 70 + (1450 - (760 + i * 70)) * e, y = 330 + i * 46 + (845 + i * 10 - (330 + i * 46)) * e - Math.sin(Math.PI * e) * 90;
      c.style.opacity = clamp(u / 0.15) * (1 - clamp((u - 0.8) / 0.2));
      c.style.transform = `translate(${x}px,${y}px) scale(${1 - 0.25 * e})`;
    });
  }
  window.__frame = (s) => {
    const { t, k, cx, cy, cursorOn, clicks, tInset, tSubmit } = s;
    stepAnimations(k);
    intro(t);
    caption(t, { tInset });
    inset(t, tInset);
    sent(t, tSubmit);
    // cursor
    if (cursorOn) {
      const u = clamp((t - cursorOn) / 0.35);
      const press = clicks.length ? Math.max(0, 1 - Math.abs(t - clicks[clicks.length - 1].t - 0.04) / 0.12) : 0;
      cur.style.opacity = easeOut(u);
      cur.style.transform = `translate(${cx - 4}px,${cy - 3}px) scale(${1 - .14 * press})`;
    }
    // click ripples
    while (ripples.length < clicks.length) { const r = document.createElement("div"); r.className = "ripple"; fx.insertBefore(r, cur); ripples.push(r); }
    clicks.forEach((c, i) => {
      const u = (t - c.t) / 0.55, r = ripples[i];
      if (u < 0 || u > 1) { r.style.opacity = 0; return; }
      r.style.left = c.x + "px"; r.style.top = c.y + "px";
      r.style.opacity = (1 - u) * .9; r.style.transform = `scale(${1 + easeOut(u) * 3.2})`;
    });
    // gentle green edge pulse on submit, steady glow while agents wake
    const pu = clamp((t - tSubmit) / 1.6);
    const base = t > tInset ? 0.5 * clamp((t - tInset) / 1.2) * (1 - clamp((t - (tInset + 5.2)) / 0.6)) : 0;
    const pulse = pu > 0 && pu < 1 ? Math.sin(pu * Math.PI) : 0;
    edge.style.boxShadow = `inset 0 0 ${110 + 70 * pulse}px 0 rgba(61,255,138,${(0.07 * base + 0.32 * pulse).toFixed(3)})`;
    const ac = fx.querySelector(".clear"), au = clamp((t - (tInset + 5.2)) / 0.6);
    ac.style.opacity = easeOut(au); ac.style.transform = `translateX(-50%) translateY(${(1 - easeBack(au)) * 24}px) scale(${.92 + .08 * easeBack(au)})`;
    // fade to black over the last 0.5s
    black.style.opacity = clamp((t - 35.5) / 0.5);
  };
  window.__target = (spec) => {
    const vis = n => { const r = n.getBoundingClientRect(); return r.width > 2 && r.height > 2 && getComputedStyle(n).visibility !== "hidden"; };
    let els = [...document.querySelectorAll(spec.css)].filter(vis);
    if (spec.text) els = els.filter(n => n.textContent.trim().startsWith(spec.text));
    const el = els[spec.nth || 0];
    if (!el) return null;
    const r = el.getBoundingClientRect();
    return { x: r.left + r.width * (spec.fx ?? .5), y: r.top + r.height * (spec.fy ?? .5) };
  };
};

// ---------------------------------------------------------------- main
const fail = m => { console.error("capture failed: " + m); process.exitCode = 1; };
const lerp = (a, b, u) => a + (b - a) * u;
const easeIO = x => x < .5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2;

async function main() {
  fs.mkdirSync(OUT, { recursive: true });
  for (const f of fs.readdirSync(OUT)) if (f.startsWith("frame_")) fs.unlinkSync(path.join(OUT, f));
  const demo = await startDemo();
  let browser;
  const cleanup = () => { try { demo.stop(); } catch {} };
  process.on("SIGINT", () => { cleanup(); process.exit(130); });
  try {
    browser = await chromium.launch();
    const page = await browser.newPage({ viewport: { width: 1920, height: 1080 }, deviceScaleFactor: 1, bypassCSP: true });
    page.on("pageerror", e => console.error("pageerror: " + e.message));
    await page.goto(demo.launch);
    await page.waitForSelector("section.decision");
    await page.addStyleTag({ content: PAGE_CSS });
    await page.evaluate(PAGE_FN);
    await page.waitForTimeout(400);
    const ids = { ship: demo.items.ship.id };
    const { acts, ev, tSubmit } = buildScript(ids);
    const tInset = tSubmit + 1.2;      // agent log slides in once the folds have landed
    const tAllClear = tInset + 5.2;
    ev.unshift({ t: 1.0, type: "board_snap", note: "board staggers in; cards land by kind color; counts tick up" });
    ev.push({ t: tSubmit + 0.1, type: "fold", note: "queued answers leave the board; Answers sent; counts tick down" });
    ev.push({ t: tInset, type: "agent_inset", note: "terminal inset: answer received, continuing" });
    ev.push({ t: tAllClear, type: "all_clear", note: "counts at zero, calm hold" });
    const state = { x: 1500, y: 880, cursorOn: 0, moving: null, clicks: [], done: new Set(), lastMouse: null, typed: 0 };
    let inSubmit = false;
    let submitSeen = null;

    for (let k = 0; k < N; k++) {
      const t = k / FPS;
      // 1) fire interactions whose time has come (always run, even for skipped frames, to keep state exact)
      for (let i = 0; i < acts.length; i++) {
        const a = acts[i];
        if (state.done.has(i) || a.t > t + 1e-9) continue;
        state.done.add(i);
        if (a.type === "cursor_on") state.cursorOn = a.t;
        else if (a.type === "move") state.moving = { ...a, from: { x: state.x, y: state.y } };
        else if (a.type === "click") {
          await page.mouse.down(); await page.mouse.up();
          state.clicks.push({ t, x: state.x, y: state.y });
        } else if (a.type === "type") {
          state.typing = { ...a, n: 0 };
        } else if (a.type === "key") await page.keyboard.press(a.key);
        else if (a.type === "submit") inSubmit = true;
        if (a.type === "click" && inSubmit && submitSeen === null) {
          submitSeen = t;
          // wait for the real round trip without advancing any animation clocks
          await page.waitForFunction(() => !document.body.hasAttribute("data-answering"), null, { timeout: 15000 }).catch(() => {});
          await page.waitForTimeout(250);
        }
      }
      // typing: characters typed so far is a pure function of t
      if (state.typing) {
        const ty = state.typing, want = Math.min(ty.text.length, Math.floor((t - ty.t) * ty.cps) + 1);
        if (want > ty.n) { await page.keyboard.type(ty.text.slice(ty.n, want)); ty.n = want; }
      }
      // 2) cursor position
      const m = state.moving;
      if (m) {
        const u = Math.min(1, (t - m.t) / m.dur);
        const to = await page.evaluate(s => window.__target(s), m.sel);
        if (!to) { await page.screenshot({ path: path.join(PROMO, "out", "fail.png") }).catch(() => {}); fail(`no target for ${JSON.stringify(m.sel)} at t=${t.toFixed(2)}`); return; }
        const e = easeIO(u), arc = Math.sin(Math.PI * e) * Math.min(70, Math.hypot(to.x - m.from.x, to.y - m.from.y) * 0.12);
        state.x = lerp(m.from.x, to.x, e) + arc * 0.5; state.y = lerp(m.from.y, to.y, e) - arc;
        if (u >= 1) { state.x = to.x; state.y = to.y; state.moving = null; }
        if (!state.lastMouse || Math.abs(state.lastMouse.x - state.x) + Math.abs(state.lastMouse.y - state.y) > 0.5) {
          await page.mouse.move(state.x, state.y); state.lastMouse = { x: state.x, y: state.y };
        }
      }
      // 3) overlay + animation stepping, then settle one paint
      await page.evaluate(__frame_call, { t, k, cx: state.x, cy: state.y, cursorOn: state.cursorOn || 0, clicks: state.clicks, tInset, tSubmit });
      await page.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))));
      if (k < FROM || k > TO) continue;
      await page.screenshot({ path: path.join(OUT, `frame_${String(k).padStart(5, "0")}.png`), animations: "allow", caret: "initial" });
      if (k % 60 === 0) process.stdout.write(`frame ${k}/${N}\r`);
    }
    // final-state sanity for the report
    const tally = await page.evaluate(() => document.querySelector("#tally")?.textContent);
    ev.sort((a, b) => a.t - b.t);
    const events = ev.map(e => ({ t: +e.t.toFixed(2), type: e.type, note: e.note || "" }));
    fs.mkdirSync(path.join(PROMO, "out"), { recursive: true });
    if (FROM === 0 && TO === N - 1) fs.writeFileSync(path.join(PROMO, "out", "real_events.json"), JSON.stringify({ events }, null, 2));
    console.log(`\nok: ${TO - FROM + 1} frames -> ${OUT}; final tally: ${tally}; tSubmit=${tSubmit.toFixed(2)} tInset=${tInset.toFixed(2)}`);
  } catch (e) {
    fail(String(e.message || e).split("\n")[0]);
  } finally {
    try { await browser?.close(); } catch {}
    cleanup();
  }
}
const __frame_call = s => window.__frame(s);
main();
