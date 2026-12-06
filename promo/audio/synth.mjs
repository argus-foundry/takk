// Takk promo score + SFX. Pure Node ESM, no dependencies, fully seeded.
// Usage: node audio/synth.mjs   (run from promo/ or anywhere)
// Reads ../timeline.json and ../out/real_events.json (if present), writes ../out/audio/mix.wav (+ mix.m4a).
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';

const SR = 44100;
const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..');
const TL = JSON.parse(fs.readFileSync(path.join(root, 'timeline.json'), 'utf8'));
const TOTAL = TL.total;
const N = Math.round(TOTAL * SR);
const S = Object.fromEntries(TL.scenes.map((s) => [s.id, s]));
const E = TL.events;
const TARGET_LUFS = -16;
const CEIL = 0.76; // limiter ceiling (linear), about -1.9 dBFS, leaves room for inter-sample peaks

// ---------- real-section events (retimable) ----------
const realFile = path.resolve(root, TL.real_events_file || 'out/real_events.json');
let realEvents = TL.real_events_default;
let realSource = 'timeline.json real_events_default';
if (fs.existsSync(realFile)) {
  try {
    const j = JSON.parse(fs.readFileSync(realFile, 'utf8'));
    if (Array.isArray(j.events) && j.events.length) { realEvents = j.events; realSource = path.relative(root, realFile); }
  } catch (e) { console.warn('real_events.json unreadable, using defaults:', e.message); }
}

// ---------- utilities ----------
function mulberry32(a) {
  return function () {
    a |= 0; a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
let rng = mulberry32(1);
const seed = (n) => { rng = mulberry32(n); };
const rnd = () => rng();
const clamp = (x, a, b) => Math.min(b, Math.max(a, x));
const lerp = (a, b, u) => a + (b - a) * u;
const mtof = (m) => 440 * 2 ** ((m - 69) / 12);
const TAU = Math.PI * 2;
const newBus = () => ({ L: new Float32Array(N), R: new Float32Array(N) });
const panGains = (p) => { const a = (clamp(p, -1, 1) + 1) * Math.PI / 4; return [Math.cos(a), Math.sin(a)]; };

function blep(t, dt) {
  if (t < dt) { t /= dt; return t + t - t * t - 1; }
  if (t > 1 - dt) { t = (t - 1) / dt; return t * t + t + t + 1; }
  return 0;
}

// ---------- instruments ----------
// tone: ADSR chip voice. wave: square|pulse|tri|saw|sine. chorus = detune cents for 2 panned voices.
function tone(bus, t0, dur, freq, o = {}) {
  const wave = o.wave ?? 'square', duty = o.duty ?? 0.5, vol = o.vol ?? 0.2, pan = o.pan ?? 0;
  const a = o.a ?? 0.005, d = o.d ?? 0.08, s = o.s ?? 0.6, r = o.r ?? 0.08;
  const slide = o.slide ?? 0, vib = o.vib ?? 0, vibRate = o.vibRate ?? 5.5;
  const amRate = o.am ?? 0, amDepth = o.amDepth ?? 0.6, lpHz = o.lp ?? 0, steps = o.steps ?? 0;
  const voices = o.chorus ? [[-o.chorus, -0.45], [o.chorus, 0.45]] : [[o.det ?? 0, 0]];
  const total = dur + r, n = Math.floor(total * SR), i0 = Math.round(t0 * SR);
  const sl = dur < a ? dur / a : dur < a + d ? 1 - (1 - s) * (dur - a) / d : s;
  const dyn = slide !== 0 || vib !== 0;
  for (const [cents, vp] of voices) {
    const [gl, gr] = panGains(pan + vp);
    const vg = vol / Math.sqrt(voices.length);
    let ph = voices.length > 1 ? rnd() : 0;
    let lps = 0;
    const lpa = lpHz ? 1 - Math.exp(-TAU * lpHz / SR) : 1;
    const fBase = freq * 2 ** (cents / 1200);
    let f = fBase;
    for (let i = 0; i < n; i++) {
      const idx = i0 + i;
      if (idx >= N) break;
      if (idx < 0) continue;
      const t = i / SR;
      if (dyn) {
        f = fBase * 2 ** (slide * (i / n) / 12);
        if (vib) f *= 1 + vib * Math.sin(TAU * vibRate * t) * Math.min(1, t / 0.2);
      }
      const dt = f / SR;
      ph += dt; if (ph >= 1) ph -= 1;
      let v;
      switch (wave) {
        case 'pulse': case 'square': {
          v = ph < duty ? 1 : -1;
          v += blep(ph, dt) - blep((ph + 1 - duty) % 1, dt);
          break;
        }
        case 'saw': v = 2 * ph - 1 - blep(ph, dt); break;
        case 'tri': v = 4 * Math.abs(ph - 0.5) - 1; break;
        default: v = Math.sin(TAU * ph);
      }
      if (steps) v = Math.round(v * steps) / steps;
      let e;
      if (t < dur) e = t < a ? t / a : t < a + d ? 1 - (1 - s) * (t - a) / d : s;
      else e = sl * Math.max(0, 1 - (t - dur) / r);
      if (amRate) e *= 1 - amDepth * (0.5 + 0.5 * Math.sin(TAU * amRate * t));
      v *= e * vg;
      if (lpHz) { lps += lpa * (v - lps); v = lps; }
      bus.L[idx] += v * gl; bus.R[idx] += v * gr;
    }
  }
}

// bell: additive inharmonic-ish sines, for chimes/pings
function bell(bus, t0, midi, o = {}) {
  const f = mtof(midi), vol = o.vol ?? 0.1, len = o.len ?? 0.6, pan = o.pan ?? 0;
  const parts = [[1, 1, 1], [2.0, 0.45, 0.6], [2.76, 0.2, 0.35], [4.07, 0.12, 0.2]];
  for (const [m, g, dk] of parts) {
    if (f * m > 14000) continue;
    tone(bus, t0, 0.001, f * m, { wave: 'sine', vol: vol * g, pan, a: 0.001, d: 0.001, s: 1, r: len * dk, am: o.am ?? 0, amDepth: o.amDepth ?? 0.3 });
  }
  // use exponential-ish tail by stacking two lengths
}

// noise: filtered noise with optional sweep. type lp|hp|bp. env: attack + exp decay (tau) or custom env(u,t)
function noise(bus, t0, dur, o = {}) {
  const vol = o.vol ?? 0.3, type = o.type ?? 'bp', q = o.q ?? 1.2, a = o.a ?? 0.002;
  const tau = o.tau ?? 0, f0 = o.f0 ?? 2000, f1 = o.f1 ?? f0, curve = o.curve ?? 1;
  const p0 = o.pan ?? 0, p1 = o.pan1 ?? p0;
  const hold = Math.max(1, o.crush ?? 1), bits = o.bits ?? 0, amRate = o.am ?? 0, amDepth = o.amDepth ?? 0.7;
  const n = Math.floor(dur * SR), i0 = Math.round(t0 * SR), damp = 1 / q;
  let low = 0, band = 0, held = 0;
  for (let i = 0; i < n; i++) {
    const idx = i0 + i;
    if (idx >= N) break;
    if (idx < 0) continue;
    const t = i / SR, u = i / n;
    const fc = f0 * (f1 / f0) ** (u ** curve);
    const ff = Math.min(1.0, 2 * Math.sin(Math.PI * Math.min(fc, 7000) / SR));
    if (i % hold === 0) held = rnd() * 2 - 1;
    let x = held;
    if (bits) { const L = 2 ** bits; x = Math.round(x * L) / L; }
    low += ff * band;
    const high = x - low - damp * band;
    band += ff * high;
    let y = type === 'lp' ? low : type === 'hp' ? high : band * damp * 1.4;
    let e = o.env ? o.env(u, t) : (t < a ? t / a : 1) * (tau ? Math.exp(-(t - a) / tau) : 1);
    const tail = (n - i) / SR; if (tail < 0.004) e *= tail / 0.004;
    if (amRate) e *= 1 - amDepth * (0.5 + 0.5 * Math.sin(TAU * amRate * t));
    y *= e * vol;
    const [gl, gr] = panGains(lerp(p0, p1, u));
    bus.L[idx] += y * gl; bus.R[idx] += y * gr;
  }
}

// ---------- effects ----------
function applyGain(bus, pts) { // pts: [[t,gain],...] linear
  let k = 0;
  for (let i = 0; i < N; i++) {
    const t = i / SR;
    while (k < pts.length - 2 && t >= pts[k + 1][0]) k++;
    const [ta, ga] = pts[k], [tb, gb] = pts[Math.min(k + 1, pts.length - 1)];
    const g = t <= ta ? ga : t >= tb ? gb : lerp(ga, gb, (t - ta) / (tb - ta));
    bus.L[i] *= g; bus.R[i] *= g;
  }
}
function lowpassVar(bus, pts) { // time-varying 2x one-pole, pts [[t,hz]] log-interp
  let k = 0; const s = [0, 0, 0, 0];
  for (let i = 0; i < N; i++) {
    const t = i / SR;
    while (k < pts.length - 2 && t >= pts[k + 1][0]) k++;
    const [ta, fa] = pts[k], [tb, fb] = pts[Math.min(k + 1, pts.length - 1)];
    const hz = t <= ta ? fa : t >= tb ? fb : fa * (fb / fa) ** ((t - ta) / (tb - ta));
    const c = 1 - Math.exp(-TAU * hz / SR);
    s[0] += c * (bus.L[i] - s[0]); s[1] += c * (s[0] - s[1]); bus.L[i] = s[1];
    s[2] += c * (bus.R[i] - s[2]); s[3] += c * (s[2] - s[3]); bus.R[i] = s[3];
  }
}
function lowpassFixed(bus, hz) { lowpassVar(bus, [[0, hz], [TOTAL, hz]]); }
function pingpong(src, dst, time, fb, wet, lpHz = 3500) {
  const d = Math.round(time * SR), bl = new Float32Array(d), br = new Float32Array(d);
  const c = 1 - Math.exp(-TAU * lpHz / SR); let ll = 0, lr = 0, p = 0;
  for (let i = 0; i < N; i++) {
    const inL = src.L[i], inR = src.R[i];
    const oL = bl[p], oR = br[p];
    ll += c * (oL - ll); lr += c * (oR - lr);
    bl[p] = inR * 0.5 + lr * fb; br[p] = inL * 0.5 + ll * fb; // cross-feed
    dst.L[i] += inL + oL * wet; dst.R[i] += inR + oR * wet;
    if (++p >= d) p = 0;
  }
}
function reverb(bus, { room = 0.8, damp = 0.4, wet = 0.2, pre = 0.012 }) {
  const combsL = [1116, 1188, 1277, 1356, 1422, 1491], combsR = combsL.map((x) => x + 23);
  const apL = [556, 441, 341, 225], apR = apL.map((x) => x + 11);
  const mk = (arr) => arr.map((l) => ({ b: new Float32Array(l), p: 0, s: 0 }));
  const cL = mk(combsL), cR = mk(combsR), aL = mk(apL), aR = mk(apR);
  const pd = Math.round(pre * SR), pb = new Float32Array(pd || 1); let pp = 0;
  const run = (x, cs, as) => {
    let y = 0;
    for (const c of cs) {
      const o = c.b[c.p]; c.s += (1 - damp) * (o - c.s); c.b[c.p] = x + c.s * room;
      if (++c.p >= c.b.length) c.p = 0; y += o;
    }
    y *= 0.2;
    for (const a of as) {
      const o = a.b[a.p]; const w = y + o * 0.5; a.b[a.p] = w; y = o - y * 0.5;
      if (++a.p >= a.b.length) a.p = 0;
    }
    return y;
  };
  for (let i = 0; i < N; i++) {
    let x = (bus.L[i] + bus.R[i]) * 0.5;
    if (pd) { const o = pb[pp]; pb[pp] = x; x = o; if (++pp >= pd) pp = 0; }
    bus.L[i] += run(x, cL, aL) * wet * 3; bus.R[i] += run(x, cR, aR) * wet * 3;
  }
}
const addInto = (dst, src, g = 1) => { for (let i = 0; i < N; i++) { dst.L[i] += src.L[i] * g; dst.R[i] += src.R[i] * g; } };

// ---------- buses ----------
const B = {
  tensArp: newBus(), tens: newBus(), themeArp: newBus(), theme: newBus(),
  realArp: newBus(), real: newBus(), sfx: newBus(), sting: newBus(),
};

// ======================================================================
// SECTION 1: desk / cubicle / screens (0 - 23s)  C minor, 96 bpm, dark
// ======================================================================
const T_END = S.screens.end;               // 23.0
const BPM_T = 96, BEAT_T = 60 / BPM_T, BAR_T = BEAT_T * 4;
const TENS = [ // chord per bar: Cm | Ab | Fm | G (dominant, major third = harmonic-minor tension)
  { root: 36, third: 3, name: 'Cm' }, { root: 32, third: 4, name: 'Ab' },
  { root: 29, third: 3, name: 'Fm' }, { root: 31, third: 4, name: 'G' },
];
(function tension() {
  seed(101);
  const nBars = Math.ceil((T_END - S.desk.start) / BAR_T);
  for (let b = 0; b < nBars; b++) {
    const c = TENS[b % 4], bt = S.desk.start + b * BAR_T;
    if (bt >= T_END) break;
    const prog = clamp((bt - S.desk.start) / T_END, 0, 1);
    // bass: quarter-note square pulse, 16ths in last third
    const sub = bt > S.screens.start + 5 ? 4 : 2; // notes per beat
    for (let k = 0; k < 4 * sub; k++) {
      const t = bt + k * (BEAT_T / sub);
      if (t >= T_END - 0.05) break;
      const strong = k % sub === 0;
      if (!strong && sub === 2 && b % 2 === 0) continue; // sparse off-beats on even bars
      tone(B.tens, t, BEAT_T / sub * 0.62, mtof(c.root + (k % (sub * 2) === sub * 2 - 1 && sub === 4 ? 12 : 0)), {
        wave: 'pulse', duty: 0.35, vol: (strong ? 0.2 : 0.11) * lerp(0.75, 1.05, prog), a: 0.004, d: 0.07, s: 0.5, r: 0.05, lp: 600,
      });
    }
    // cold pad: root+fifth, soft attack
    tone(B.tens, bt, BAR_T, mtof(c.root + 24), { wave: 'square', duty: 0.5, vol: 0.04 * lerp(0.6, 1, prog), a: 0.9, d: 0.3, s: 0.8, r: 0.8, chorus: 9, lp: 900 });
    tone(B.tens, bt, BAR_T, mtof(c.root + 24 + 7), { wave: 'square', duty: 0.5, vol: 0.03 * lerp(0.6, 1, prog), a: 1.1, d: 0.3, s: 0.8, r: 0.8, chorus: 9, lp: 900 });
    // arp: 16th grid, density builds with the popups
    const pool = [0, c.third, 7, 12, 12 + c.third, 19].map((x) => 60 + c.root - 36 + x + 12);
    for (let k = 0; k < 16; k++) {
      const t = bt + k * BEAT_T / 4;
      if (t >= T_END - 0.05 || t < 2.0) continue;
      const u = clamp((t - 3) / (T_END - 3), 0, 1);
      const dens = 0.1 + 0.9 * u ** 1.4;
      const roll = rnd(), pick = rnd();
      if (roll > dens) continue;
      const m = pool[Math.min(pool.length - 1, Math.floor(pick * (2 + 4 * u)))];
      tone(B.tensArp, t, BEAT_T / 4 * 0.5, mtof(m), { wave: 'pulse', duty: 0.25, vol: 0.05 + 0.03 * u, pan: (rnd() - 0.5) * 0.8, a: 0.002, d: 0.06, s: 0.2, r: 0.07 });
    }
  }
  // keyboard typing: noise ticks inside the bursts (louder and faster as stress rises)
  for (const [a, bnd] of E.typing_bursts) {
    let t = a;
    while (t < bnd) {
      const u = clamp(t / T_END, 0, 1);
      const base = lerp(0.15, 0.065, u);
      const big = rnd() < 0.08;
      noise(B.sfx, t, 0.03, { type: 'bp', f0: 2200 + rnd() * 2200, q: 2.2, tau: 0.006, vol: (0.05 + 0.05 * rnd()) * lerp(0.8, 1.35, u) * (big ? 1.4 : 1), pan: -0.35 + rnd() * 0.2 });
      tone(B.sfx, t, 0.012, 170 + rnd() * 60, { wave: 'sine', slide: -10, vol: 0.03 * lerp(0.8, 1.2, u), pan: -0.3, a: 0.001, d: 0.01, s: 0, r: 0.012 });
      t += base * (0.55 + 0.9 * rnd()) * (big ? 1.6 : 1);
    }
  }
  // popup blips: rising pitch, tightening
  const scale = [0, 2, 3, 5, 7, 8, 10];
  E.popup_blips.forEach((t, i) => {
    seed(200 + i);
    const k = Math.round(i * 1.9), m = 72 + 12 * Math.floor(k / 7) + scale[k % 7];
    const len = lerp(0.1, 0.045, i / (E.popup_blips.length - 1));
    tone(B.sfx, t, len, mtof(m), { wave: 'pulse', duty: 0.25, vol: 0.085, pan: i % 2 ? 0.35 : -0.15, a: 0.001, d: 0.03, s: 0.4, r: 0.04 });
    noise(B.sfx, t, 0.012, { type: 'hp', f0: 4000, tau: 0.004, vol: 0.04, pan: i % 2 ? 0.35 : -0.15 });
  });
})();

// ======================================================================
// SECTION 2: phone (23 - 28): music nearly silent, 3 nasty buzzes, held drone
// ======================================================================
(function phone() {
  if (!S.phone) return;
  seed(301);
  // drone: C2 + G2 + a grinding D-flat; lives on the tension bus, so it follows the lowpass
  const ds = S.phone.start, de = E.code_flood;
  tone(B.sfx, ds, de - ds, mtof(36), { wave: 'pulse', duty: 0.4, vol: 0.11, a: 1.5, d: 0.5, s: 0.9, r: 0.3, am: 0.45, amDepth: 0.25, lp: 420 });
  tone(B.sfx, ds, de - ds, mtof(43), { wave: 'saw', vol: 0.035, a: 2, d: 0.5, s: 0.9, r: 0.3, chorus: 14, lp: 500 });
  tone(B.sfx, ds + 0.6, de - ds, mtof(49), { wave: 'square', vol: 0.026, a: 2.2, d: 0.5, s: 0.9, r: 0.3, am: 0.3, amDepth: 0.4, lp: 600 });
  E.phone_buzz.forEach((t, i) => {
    seed(310 + i);
    const len = 0.82, pan = [0.25, -0.2, 0.3][i % 3];
    tone(B.sfx, t, len, 58, { wave: 'square', duty: 0.45, vol: 0.15, pan, a: 0.003, d: 0.05, s: 0.9, r: 0.06, am: 26, amDepth: 0.8, lp: 700 });
    tone(B.sfx, t, len, 116, { wave: 'saw', vol: 0.06, pan, a: 0.003, d: 0.05, s: 0.9, r: 0.06, am: 26, amDepth: 0.8, lp: 1400 });
    noise(B.sfx, t, len, { type: 'bp', f0: 640, q: 3, tau: 0, env: (u) => (u < 0.03 ? u / 0.03 : u > 0.9 ? (1 - u) / 0.1 : 1), vol: 0.1, pan, am: 26, amDepth: 0.85 });
    // ring: dissonant tone pair shaking at the buzz rate
    tone(B.sfx, t, len, 1900, { wave: 'square', duty: 0.5, vol: 0.035, pan, a: 0.004, d: 0.05, s: 0.9, r: 0.05, am: 26, amDepth: 0.9, lp: 3500 });
    tone(B.sfx, t, len, 2010, { wave: 'square', duty: 0.5, vol: 0.03, pan: -pan, a: 0.004, d: 0.05, s: 0.9, r: 0.05, am: 26, amDepth: 0.9, lp: 3500 });
    // table knock at the start of each buzz
    tone(B.sfx, t, 0.06, 160, { wave: 'sine', slide: -14, vol: 0.14, pan, a: 0.001, d: 0.05, s: 0, r: 0.05 });
  });
})();

// ======================================================================
// SECTION 3: crt + fly (28 - 38.5): flood, box, glass, tunnel, flash
// ======================================================================
(function flood() {
  seed(401);
  const t0 = E.code_flood, tg = E.glass_break, tf = E.fly_start, tF = E.flash;
  // riser: bandpassed noise sweeping up through the whole crt scene
  noise(B.sfx, t0, tg - t0, { type: 'bp', f0: 250, f1: 5500, q: 1.6, curve: 1.6, vol: 0.14, pan: -0.4, pan1: 0.4, env: (u) => 0.12 + 0.88 * u * u });
  // falling-digit arp (ascending C minor pentatonic, 16ths, glitchy)
  const pent = [0, 3, 5, 7, 10];
  const stp = 0.125;
  let i = 0;
  for (let t = t0; t < tf - 0.01; t += stp, i++) {
    const u = (t - t0) / (tf - t0);
    const k = i % 15, m = 60 + 12 * Math.floor(k / 5) + pent[k % 5];
    const r = rnd();
    if (r < 0.14) continue; // dropout
    const reps = r > 0.9 ? 3 : 1;
    for (let q = 0; q < reps; q++) {
      tone(B.tens, t + q * stp / 3, stp * 0.4 / reps * 1.5, mtof(m), { wave: 'pulse', duty: 0.125, vol: lerp(0.03, 0.06, u), pan: (rnd() - 0.5) * 1.2, a: 0.001, d: 0.03, s: 0.3, r: 0.03, steps: 8 });
    }
  }
  // glitch stutters, denser as the flood builds
  const nG = 34;
  for (let g = 0; g < nG; g++) {
    const u = (g / nG) ** 1.3, t = t0 + 0.2 + u * (tg - t0 - 0.4);
    const len = 0.03 + rnd() * 0.07, reps = 2 + Math.floor(rnd() * 3), pan = (rnd() - 0.5) * 1.6;
    const f = 800 + rnd() * 4500;
    for (let q = 0; q < reps; q++) noise(B.sfx, t + q * (len + 0.012), len, { type: 'bp', f0: f, q: 3, crush: 2 + Math.floor(rnd() * 8), bits: 3, tau: len * 0.8, vol: 0.08, pan });
  }
  // box appears: click + two-note chime
  const tb = E.box_appear;
  noise(B.sfx, tb, 0.02, { type: 'hp', f0: 3000, tau: 0.005, vol: 0.14 });
  bell(B.sfx, tb + 0.01, 79, { vol: 0.11, len: 0.8, pan: -0.1 });
  bell(B.sfx, tb + 0.12, 86, { vol: 0.1, len: 0.9, pan: 0.1 });
  tone(B.sfx, tb, 0.12, 98, { wave: 'sine', slide: -6, vol: 0.12, a: 0.001, d: 0.1, s: 0, r: 0.05 });
  // glass break
  seed(410);
  noise(B.sfx, tg, 0.7, { type: 'hp', f0: 2500, tau: 0.1, vol: 0.32, pan: 0 });
  noise(B.sfx, tg, 0.05, { type: 'bp', f0: 1500, q: 0.7, tau: 0.008, vol: 0.4 });
  tone(B.sfx, tg, 0.5, 110, { wave: 'sine', slide: -24, vol: 0.28, a: 0.001, d: 0.4, s: 0, r: 0.1 });
  for (let s = 0; s < 20; s++) {
    const ts = tg + 0.01 + s * 0.02 + rnd() * 0.12;
    bell(B.sfx, ts, 100 + Math.floor(rnd() * 28), { vol: 0.045 + 0.04 * rnd(), len: 0.25 + 0.5 * rnd(), pan: (rnd() - 0.5) * 1.6 });
  }
  // fly: doppler passes (rise then fall), faster and faster
  const passes = [33.25, 34.2, 35.0, 35.65, 36.2, 36.65, 37.05, 37.4];
  passes.forEach((tp, k) => {
    seed(420 + k);
    const up = 0.26 - k * 0.012, dn = 0.38 - k * 0.02, dir = k % 2 ? 1 : -1, vol = 0.1 + 0.018 * k;
    noise(B.sfx, tp, up, { type: 'bp', f0: 500, f1: 4500, q: 1.8, vol, pan: dir * -0.9, pan1: 0, env: (u) => u ** 1.5 });
    noise(B.sfx, tp + up, dn, { type: 'bp', f0: 4500, f1: 400, q: 1.8, vol, pan: 0, pan1: dir * 0.9, env: (u) => (1 - u) ** 1.6 });
    tone(B.sfx, tp, up + dn, mtof(52 + 3 * k), { wave: 'saw', slide: 7, vol: 0.05, pan: dir * -0.6, a: up * 0.9, d: 0.01, s: 1, r: dn, lp: 2400 });
  });
  // tunnel: continuous exponential pitch sweep + noise bed rising into the flash
  tone(B.sfx, tf, tF - tf, 90, { wave: 'saw', slide: 48, vol: 0.08, a: 0.5, d: 0.2, s: 1, r: 0.02, chorus: 12, lp: 5000 });
  noise(B.sfx, tf, tF - tf, { type: 'bp', f0: 300, f1: 6500, q: 0.9, curve: 2, vol: 0.17, env: (u) => 0.15 + 0.85 * u ** 1.5 });
  // fly arp: doubled speed, climbing
  let j = 0;
  for (let t = tf; t < tF - 0.02; t += 0.0625, j++) {
    const u = (t - tf) / (tF - tf);
    const m = 48 + 12 * Math.floor((j * 0.22) / 5) + pent[Math.floor(j * 0.22) % 5];
    tone(B.tens, t, 0.05, mtof(Math.min(m + 12, 108)), { wave: 'pulse', duty: 0.125, vol: lerp(0.04, 0.07, u), pan: Math.sin(j * 0.7) * 0.7, a: 0.001, d: 0.02, s: 0.3, r: 0.02, steps: 8 });
  }
  // drone climbs through the crt and fly, riding up an octave and a half
  tone(B.tens, t0, tF - t0, mtof(36), { wave: 'pulse', duty: 0.4, slide: 19, vol: 0.12, a: 0.2, d: 0.2, s: 1, r: 0.02, chorus: 10, lp: 1400 });
  // flash: rising sweep peak then a noise-burst impact, then nothing
  seed(450);
  noise(B.sfx, tF - 0.35, 0.35, { type: 'bp', f0: 2000, f1: 7000, q: 0.8, vol: 0.3, env: (u) => u * u });
  noise(B.sfx, tF, 0.5, { type: 'lp', f0: 9000, f1: 400, q: 0.7, curve: 0.5, tau: 0.13, vol: 0.55 });
  noise(B.sfx, tF, 0.25, { type: 'hp', f0: 3000, tau: 0.06, vol: 0.3 });
  tone(B.sfx, tF, 0.7, 85, { wave: 'sine', slide: -20, vol: 0.4, a: 0.001, d: 0.5, s: 0, r: 0.15 });
  tone(B.sfx, tF, 0.25, 1200, { wave: 'saw', slide: 12, vol: 0.12, a: 0.001, d: 0.15, s: 0, r: 0.1, chorus: 20 });
})();

// ======================================================================
// SECTION 4: loft + walk (38.5 - 54): D dorian, 85.7 bpm (beat = footstep spacing)
// ======================================================================
const BEAT_L = E.footsteps.length > 1 ? (E.footsteps[E.footsteps.length - 1] - E.footsteps[0]) / (E.footsteps.length - 1) : 0.7;
const BAR_L = BEAT_L * 4;
const LOFT = [
  { name: 'Dm9', bass: 38, tones: [62, 65, 69, 72, 76] },
  { name: 'G6', bass: 43, tones: [59, 62, 64, 67, 71] },
  { name: 'Cmaj7', bass: 36, tones: [60, 64, 67, 71, 74] },
  { name: 'Am7', bass: 45, tones: [57, 60, 64, 67, 72] },
];
const LOFT_MEL = [ // [midi, beats] per bar (originally composed motif in D dorian)
  [[74, 1.5], [72, 0.5], [69, 1], [72, 1]],
  [[71, 1.5], [69, 0.5], [67, 2]],
  [[67, 1], [71, 1], [72, 1], [76, 1]],
  [[74, 2], [72, 1], [69, 1]],
];
(function loft() {
  seed(501);
  const start = S.loft.start, end = S.zoom.end - 2; // last bar start limit
  const fs0 = E.footsteps[0] ?? start;
  const origin = fs0 - BAR_L * Math.ceil((fs0 - start) / BAR_L);
  // hum pedal: loft_hum_start .. zoom start
  tone(B.theme, E.loft_hum_start, S.zoom.start - E.loft_hum_start, mtof(38), { wave: 'tri', steps: 16, vol: 0.07, a: 2.5, d: 0.3, s: 1, r: 1.2, lp: 500 });
  tone(B.theme, E.loft_hum_start + 0.2, S.zoom.start - E.loft_hum_start, mtof(45), { wave: 'sine', vol: 0.03, a: 3, d: 0.3, s: 1, r: 1.2 });
  noise(B.theme, E.loft_hum_start, S.zoom.start - E.loft_hum_start, { type: 'lp', f0: 700, q: 0.7, vol: 0.02, env: (u) => Math.min(1, u * 6) * Math.min(1, (1 - u) * 6) });
  // a lone high bell in the hush
  bell(B.theme, E.loft_hum_start + 0.6, 81, { vol: 0.05, len: 1.8, pan: 0.2 });
  for (let b = 0; origin + b * BAR_L < end; b++) {
    const bt = origin + b * BAR_L, c = LOFT[((b % 4) + 4) % 4];
    if (bt + BAR_L < start) continue;
    const intro = bt < start + 0.8 + 1e-6 && bt < E.cards_fly[0] - 0.3; // hush bar
    const vgate = intro ? 0.4 : 1;
    // pad
    c.tones.slice(0, 4).forEach((m, k) => {
      tone(B.theme, bt, BAR_L + 0.3, mtof(m), { wave: 'square', duty: 0.5, vol: 0.03 * vgate, a: 0.9, d: 0.5, s: 0.7, r: 1.0, chorus: 8, lp: 1700, pan: (k - 1.5) * 0.25 });
    });
    // warm triangle bass (16-step quantised = the old console triangle)
    const bassVol = intro ? 0.12 : 0.27;
    const bn = (beat, len, m) => tone(B.theme, bt + beat * BEAT_L, len * BEAT_L, mtof(m), { wave: 'tri', steps: 16, vol: bassVol, a: 0.01, d: 0.1, s: 0.8, r: 0.12 });
    bn(0, 1.5, c.bass); bn(2, 1.0, c.bass + 7); bn(3.5, 0.45, c.bass + 12);
    if (intro) continue;
    // soft arp, eighths, up and back
    const pat = [0, 2, 4, 2, 1, 3, 4, 3];
    for (let k = 0; k < 8; k++) {
      const m = c.tones[pat[k]] + 12;
      tone(B.themeArp, bt + k * BEAT_L / 2, BEAT_L * 0.4, mtof(m), { wave: 'pulse', duty: 0.125, vol: 0.04, pan: (k % 2 ? 0.35 : -0.35), a: 0.002, d: 0.1, s: 0.15, r: 0.1 });
    }
    // light hat on offbeats
    for (let k = 0; k < 4; k++) noise(B.theme, bt + (k + 0.5) * BEAT_L, 0.05, { type: 'hp', f0: 7500, q: 1, tau: 0.018, vol: 0.03, pan: k % 2 ? 0.3 : -0.3 });
    // melody (starts the bar after the cards begin)
    if (b >= 1 && bt < S.walk.end - 0.1) {
      let t = bt;
      const mel = LOFT_MEL[((b - 1) % 4 + 4) % 4];
      mel.forEach(([m, beats], idx) => {
        const last = bt > S.walk.start + 3 && idx === mel.length - 1;
        tone(B.themeArp, t, beats * BEAT_L * 0.92, mtof(m + (b >= 5 && idx === 0 ? 12 : 0)), { wave: 'pulse', duty: 0.5, vol: 0.075, vib: 0.006, vibRate: 5, a: 0.012, d: 0.12, s: 0.65, r: 0.25, lp: 3200, chorus: last ? 6 : 0, pan: 0.1 });
        t += beats * BEAT_L;
      });
    }
  }
  // cards fly: soft whoosh + pop
  E.cards_fly.forEach((t, i) => {
    seed(520 + i);
    const dir = i % 2 ? 1 : -1;
    noise(B.sfx, t, 0.32, { type: 'bp', f0: 500, f1: 3800, q: 1.4, vol: 0.09, pan: -dir * 0.7, pan1: dir * 0.4, env: (u) => Math.sin(Math.PI * u ** 0.8) });
    tone(B.sfx, t + 0.28, 0.07, mtof(79 + (i % 4) * 2), { wave: 'sine', slide: 5, vol: 0.09, pan: dir * 0.4, a: 0.002, d: 0.06, s: 0, r: 0.05 });
    noise(B.sfx, t + 0.28, 0.02, { type: 'hp', f0: 3000, tau: 0.006, vol: 0.05, pan: dir * 0.4 });
  });
  // footsteps: soft thumps
  E.footsteps.forEach((t, i) => {
    seed(540 + i);
    const g = i % 2 ? 0.85 : 1, pan = i % 2 ? 0.12 : -0.12;
    noise(B.sfx, t, 0.12, { type: 'lp', f0: 380, q: 0.8, tau: 0.04, vol: 0.28 * g, pan });
    tone(B.sfx, t, 0.1, 95, { wave: 'sine', slide: -10, vol: 0.18 * g, pan, a: 0.001, d: 0.08, s: 0, r: 0.04 });
    noise(B.sfx, t, 0.03, { type: 'bp', f0: 1800, q: 1.5, tau: 0.008, vol: 0.03 * g, pan });
  });
  // take: gentle two-note blip
  const tk = E.card_take;
  if (tk) {
  tone(B.sfx, tk, 0.09, mtof(81), { wave: 'tri', vol: 0.13, a: 0.003, d: 0.06, s: 0.3, r: 0.06 });
  tone(B.sfx, tk + 0.08, 0.14, mtof(88), { wave: 'tri', vol: 0.12, a: 0.003, d: 0.1, s: 0.3, r: 0.12 });
  bell(B.sfx, tk + 0.08, 88, { vol: 0.04, len: 0.7 });
  }
})();

// ======================================================================
// SECTION 5: zoom + pixelize (54 - 57)
// ======================================================================
(function zoom() {
  seed(601);
  const tz = E.zoom_whoosh, [p0, p1] = E.pixelize;
  noise(B.sfx, tz, S.zoom.end - tz, { type: 'bp', f0: 250, f1: 4200, q: 1.2, curve: 1.4, vol: 0.2, pan: -0.5, pan1: 0.5, env: (u) => Math.sin(Math.PI * 0.5 * u ** 1.3) * Math.min(1, (1 - u) * 5 + 0.2) });
  tone(B.sfx, tz, S.zoom.end - tz, mtof(50), { wave: 'tri', slide: 17, vol: 0.09, a: 1.2, d: 0.1, s: 1, r: 0.3, lp: 2500 });
  tone(B.sfx, tz, 0.4, mtof(38), { wave: 'sine', slide: -4, vol: 0.2, a: 0.01, d: 0.3, s: 0, r: 0.1 });
  // pixelize crackle: coarse bit-crushed clicks + blocky blips, denser to the end
  const len = p1 - p0, nC = 70;
  for (let k = 0; k < nC; k++) {
    const u = (k / nC) ** 0.8, t = p0 + u * len;
    noise(B.sfx, t, 0.012 + rnd() * 0.02, { type: 'hp', f0: 2500 + rnd() * 3000, crush: 1 + Math.floor(rnd() * 6), bits: 4, tau: 0.008, vol: 0.09 * (0.6 + u), pan: (rnd() - 0.5) * 1.6 });
  }
  const pent = [0, 2, 4, 7, 9];
  for (let k = 0; k < 14; k++) {
    const u = k / 14, t = p0 + u * len * 0.95;
    const m = 96 - Math.floor(u * 3) * 5 - pent[k % 5];
    tone(B.sfx, t, 0.03, mtof(m), { wave: 'square', duty: 0.5, steps: 4, vol: 0.05, pan: (rnd() - 0.5), a: 0.001, d: 0.02, s: 0.2, r: 0.02 });
  }
})();

// ======================================================================
// SECTION 6: pixel board + real board (41 - 85): G major, one 19-bar arrangement
// ======================================================================
// The score is laid out on the video's own beats, not on a fixed loop length:
//   bar 4  = the real board arrives (scenes.real.start, the pixelize dissolve ends)
//   bar 16 = the human hits Submit (the submit event in the real events)
//   bar 18 = the final tonic, ringing under the "All clear" shimmer
// The tempo is whatever fits 12 bars between those two moments (about 104 bpm for this cut).
// If the capture is retimed so that tempo leaves 98-114 bpm, the score falls back to 108 bpm
// and anchors only on the submit.
const R0 = (S.pixboard || S.real).start, R1 = S.real.end, RE0 = S.real.start;
const evAt = (type) => { const e = realEvents.find((x) => x && x.type === type && typeof x.t === 'number'); return e ? RE0 + e.t : null; };
const T_SUBMIT = evAt('submit') ?? RE0 + 27.6;
let BAR_R = (T_SUBMIT - RE0) / 12;
if (240 / BAR_R < 98 || 240 / BAR_R > 114) { console.warn(`real section would need ${(240 / BAR_R).toFixed(1)} bpm; using 108 bpm anchored on the submit`); BAR_R = 240 / 108; }
const BEAT_R = BAR_R / 4;
const G0 = T_SUBMIT - 16 * BAR_R;   // start of bar 0
const REAL = {
  G: { bass: 43, tones: [67, 71, 74, 79] }, D: { bass: 50, tones: [66, 69, 74, 78] },
  Em: { bass: 40, tones: [64, 67, 71, 76] }, C: { bass: 48, tones: [64, 67, 72, 76] },
  Am: { bass: 45, tones: [69, 72, 76, 79] }, Dsus: { bass: 50, tones: [67, 69, 74, 79] },
};
// Form (bar -> chord). Each part has its own melody, bass line, drums and arp so no bar-length phrase
// is simply repeated to fill time:
//   0-3   set-up   (pixel board)  G Em C D    pad, soft groove, arp from bar 2, snare fill into the drop
//   4-7   theme A  (board arrives) G D Em C    full groove, the lead theme
//   8-11  theme B  (answer phrase) Em C G D    syncopated kick, new bass line, new lead, bells
//   12-15 bridge   (clicking through boards) Am D C Dsus   drums drop out, long notes, then a snare roll and riser
//   16-17 payoff   (Submit)        G | C-D     four on the floor, octave bass, high lead with its octave double
//   18    close                    G           final chord, then it rings out under "All clear"
const FORM = ['G', 'Em', 'C', 'D', 'G', 'D', 'Em', 'C', 'Em', 'C', 'G', 'D', 'Am', 'D', 'C', 'Dsus', 'G', ['C', 'D'], 'G'];
const LEAD_A = { // theme A: one bar per chord, [midi, beats]
  G: [[79, 1.5], [74, 0.5], [71, 1], [74, 1]], D: [[78, 1.5], [74, 0.5], [69, 1], [74, 1]],
  Em: [[76, 1], [79, 1], [83, 1], [79, 1]], C: [[84, 1], [79, 1], [76, 2]],
};
const LEAD_B = [ // theme B (bars 8-11): climbs where A falls, ends on a half cadence
  [[71, 1], [76, 1], [79, 1.5], [76, 0.5]], [[79, 1], [76, 1], [72, 1], [76, 1]],
  [[74, 1], [79, 1], [83, 1.5], [81, 0.5]], [[78, 1], [81, 1], [78, 1], [74, 1]],
];
const LEAD_BRIDGE = [ // bars 12-15: long notes, rising into the downbeat
  [[81, 2], [79, 1], [76, 1]], [[78, 2], [74, 1], [78, 1]], [[79, 1], [84, 1], [83, 1], [79, 1]], [[81, 1], [79, 1], [81, 1], [86, 1]],
];
const LEAD_PAYOFF = [ // bars 16-18: Submit lands on bar 16, the last bar holds the tonic
  [[79, 1], [83, 1], [86, 1.5], [83, 0.5]], [[84, 1], [79, 1], [86, 1], [81, 1]], [[79, 3], [74, 1]],
];
(function real() {
  seed(701);
  const lead = (t, notes, o = {}) => {
    let tt = t;
    for (const [m, beats] of notes) {
      tone(B.realArp, tt, beats * BEAT_R * 0.9, mtof(m), { wave: 'pulse', duty: o.duty ?? 0.5, vol: o.vol ?? 0.07, vib: 0.005, vibRate: 5.5, a: 0.008, d: 0.1, s: 0.65, r: o.r ?? 0.18, lp: 4500, pan: o.pan ?? 0.05, chorus: o.chorus ?? 0 });
      if (o.double) tone(B.realArp, tt, beats * BEAT_R * 0.9, mtof(m + o.double), { wave: 'pulse', duty: 0.25, vol: (o.vol ?? 0.07) * 0.45, a: 0.01, d: 0.1, s: 0.5, r: 0.15, lp: 6000, pan: -0.15 });
      tt += beats * BEAT_R;
    }
  };
  const kick = (t, v = 0.22) => tone(B.real, t, 0.14, 120, { wave: 'sine', slide: -22, vol: v, a: 0.001, d: 0.1, s: 0, r: 0.03 });
  const clap = (t, v = 0.06) => noise(B.real, t, 0.12, { type: 'bp', f0: 1900, q: 1.1, tau: 0.045, vol: v });
  const hat = (t, v, pan) => noise(B.real, t, 0.05, { type: 'hp', f0: 8000, q: 1, tau: 0.014, vol: v, pan });
  const crash = (t, v) => noise(B.real, t, 0.9, { type: 'hp', f0: 5200, q: 0.8, tau: 0.3, vol: v });
  const bassLine = (bt, c, pat, vol = 0.9, wave = 'pulse') => pat.forEach((off, k) => {
    if (off === null) return;
    tone(B.real, bt + k * BEAT_R / 2, BEAT_R / 2 * 0.62, mtof(c.bass + off), { wave, duty: 0.5, vol: (k % 2 ? 0.13 : 0.17) * vol, a: 0.003, d: 0.05, s: 0.6, r: 0.04, lp: 900 });
  });
  const pad = (bt, c, vol, len = BAR_R + 0.2, rel = 0.5) => c.tones.slice(0, 3).forEach((m, k) => tone(B.real, bt, len, mtof(m - 12), { wave: 'square', duty: 0.5, vol, a: 0.3, d: 0.4, s: 0.7, r: rel, chorus: 7, lp: 1500, pan: (k - 1) * 0.3 }));
  const arp = (bt, c, seq, vol, o = {}) => seq.forEach((idx, k) => {
    if (idx === null) return;
    tone(B.realArp, bt + k * BEAT_R / 4, BEAT_R / 4 * 0.55, mtof(c.tones[idx] + (o.oct && k >= 8 ? 12 : 0)), { wave: 'pulse', duty: k % 2 ? 0.125 : 0.25, vol, pan: Math.sin(k * 0.9) * 0.5, a: 0.002, d: 0.05, s: 0.2, r: 0.05 });
  });
  const SEQ_A = [0, 1, 2, 3, 2, 1, 2, 3, 0, 1, 2, 3, 2, 1, 3, 2];
  const SEQ_B = [3, 2, 1, 0, 1, 2, 3, 2, 3, 2, 1, 2, 3, 2, 1, 0];
  const SEQ_P = [0, 2, 1, 3, 2, 3, 1, 3, 0, 2, 1, 3, 2, 3, 3, 2];
  const hats8 = (bt, v) => { for (let k = 0; k < 8; k++) hat(bt + k * BEAT_R / 2, k % 2 ? v * 1.6 : v, k % 2 ? 0.25 : -0.25); };
  const hats16 = (bt, v) => { for (let k = 0; k < 16; k++) hat(bt + k * BEAT_R / 4, (k % 4 === 0 ? 1.1 : k % 2 ? 0.55 : 0.8) * v, k % 2 ? 0.3 : -0.3); };

  for (let b = 0; b < FORM.length; b++) {
    const bt = G0 + b * BAR_R;
    if (bt + BAR_R < R0) continue;
    const chords = Array.isArray(FORM[b]) ? FORM[b] : [FORM[b]];
    const c = REAL[chords[0]];
    const part = b < 4 ? 'setup' : b < 8 ? 'A' : b < 12 ? 'B' : b < 16 ? 'bridge' : b < 18 ? 'payoff' : 'close';

    if (part === 'setup') {
      // sparse start: root and fifth on 1 and 3, then eighths; pad and arp swell in
      if (b < 2) [[0, 0], [2, 7]].forEach(([beat, off]) => tone(B.real, bt + beat * BEAT_R, BEAT_R * 1.6, mtof(c.bass + off), { wave: 'tri', steps: 16, vol: 0.2, a: 0.01, d: 0.1, s: 0.8, r: 0.12 }));
      else bassLine(bt, c, [0, 0, 12, 0, 0, 0, 12, 7], 0.8);
      kick(bt, 0.2); kick(bt + 2 * BEAT_R, 0.18);
      if (b >= 2) { clap(bt + BEAT_R, 0.045); clap(bt + 3 * BEAT_R, 0.045); }
      hats8(bt, b < 2 ? 0.012 : 0.02);
      pad(bt, c, 0.016 + 0.004 * b);
      if (b >= 2) arp(bt, c, SEQ_A, 0.026 + 0.006 * (b - 2));
      if (b === 3) { for (const k of [3, 3.25, 3.5, 3.75]) clap(bt + k * BEAT_R, 0.03 + 0.03 * (k - 3) / 0.75); }   // fill into the drop
    } else if (part === 'A') {
      if (b === 4) crash(bt, 0.07);
      bassLine(bt, c, [0, 0, 12, 0, 0, 0, 12, 7]);
      kick(bt); kick(bt + 2 * BEAT_R); clap(bt + BEAT_R); clap(bt + 3 * BEAT_R);
      hats8(bt, 0.02); arp(bt, c, SEQ_A, 0.036); pad(bt, c, 0.022);
      lead(bt, LEAD_A[chords[0]], b >= 6 ? { vol: 0.072 } : {});
    } else if (part === 'B') {
      if (b === 8) crash(bt, 0.05);
      bassLine(bt, c, [0, 12, 0, 7, 0, 12, 14, 12]);
      for (const k of [0, 1.5, 2, 3.5]) kick(bt + k * BEAT_R, k % 1 ? 0.17 : 0.22);
      clap(bt + BEAT_R); clap(bt + 3 * BEAT_R); clap(bt + 3.5 * BEAT_R, 0.025);
      hats16(bt, 0.024); arp(bt, c, SEQ_B, 0.034, { oct: true }); pad(bt, c, 0.024);
      lead(bt, LEAD_B[b - 8], { duty: 0.25, vol: 0.078, chorus: 5 });
      bell(B.real, bt, c.tones[3] + 12, { vol: 0.03, len: 1.4, pan: b % 2 ? 0.35 : -0.35 });
      bell(B.real, bt + 2.5 * BEAT_R, c.tones[1] + 24, { vol: 0.02, len: 1.0, pan: b % 2 ? -0.3 : 0.3 });
    } else if (part === 'bridge') {
      const i = b - 12;
      if (i < 2) { // stripped: long bass, offbeat hats, pad forward, slow arp
        tone(B.real, bt, BEAT_R * 2, mtof(c.bass), { wave: 'tri', steps: 16, vol: 0.2, a: 0.01, d: 0.1, s: 0.85, r: 0.15 });
        tone(B.real, bt + 2 * BEAT_R, BEAT_R * 2, mtof(c.bass + 7), { wave: 'tri', steps: 16, vol: 0.17, a: 0.01, d: 0.1, s: 0.85, r: 0.15 });
        for (const k of [0.5, 1.5, 2.5, 3.5]) hat(bt + k * BEAT_R, 0.026, k > 2 ? 0.3 : -0.3);
        pad(bt, c, 0.03, BAR_R + 0.4, 0.8);
        for (let k = 0; k < 8; k++) tone(B.realArp, bt + k * BEAT_R / 2, BEAT_R * 0.42, mtof(c.tones[[0, 1, 2, 3, 2, 1, 2, 3][k]] + 12), { wave: 'pulse', duty: 0.125, vol: 0.026, pan: k % 2 ? 0.4 : -0.4, a: 0.002, d: 0.08, s: 0.15, r: 0.1 });
        lead(bt, LEAD_BRIDGE[i], { vol: 0.058, duty: 0.5, r: 0.3 });
      } else { // the build: pumping bass, clap on 2 and 4, then a snare roll and a riser
        for (let k = 0; k < 4; k++) tone(B.real, bt + k * BEAT_R, BEAT_R * 0.8, mtof(c.bass), { wave: 'pulse', duty: 0.5, vol: 0.17, a: 0.003, d: 0.05, s: 0.6, r: 0.04, lp: 900 });
        kick(bt, 0.2); kick(bt + 2 * BEAT_R, 0.2);
        hats8(bt, 0.022); pad(bt, c, 0.03, BAR_R + 0.4, 0.8);
        const vol = i === 2 ? 0.03 : 0.04;
        arp(bt, c, SEQ_A, vol);
        if (i === 2) { clap(bt + BEAT_R); clap(bt + 3 * BEAT_R); }
        else { // snare roll over beats 2-4, last sixteenth left empty so the downbeat lands clean
          kick(bt + BEAT_R, 0.16); kick(bt + 3 * BEAT_R, 0.16);
          for (let k = 4; k < 15; k++) clap(bt + k * BEAT_R / 4, 0.02 + 0.075 * ((k - 4) / 10) ** 1.5);
        }
        lead(bt, LEAD_BRIDGE[i], { vol: 0.066, r: 0.2 });
        // riser across bars 14-15
        if (i === 2) noise(B.real, bt, BAR_R * 2 - 0.12, { type: 'bp', f0: 400, f1: 6500, q: 1.4, curve: 1.4, vol: 0.1, pan: -0.3, pan1: 0.3, env: (u) => 0.1 + 0.9 * u * u });
      }
    } else if (part === 'payoff') {
      if (b === 16) { crash(bt, 0.1); }
      const octaveBass = [0, 12, 0, 12, 0, 12, 0, 12];
      if (chords.length === 1) bassLine(bt, c, octaveBass, 1.05);
      else chords.forEach((nm, h) => bassLine(bt + h * 2 * BEAT_R, REAL[nm], [0, 12, 0, 12], 1.05));
      for (let k = 0; k < 4; k++) kick(bt + k * BEAT_R, k % 2 ? 0.16 : 0.23);
      clap(bt + BEAT_R, 0.07); clap(bt + 3 * BEAT_R, 0.07);
      hats16(bt, 0.026);
      chords.forEach((nm, h) => {
        const cc = REAL[nm], hb = bt + h * (chords.length === 1 ? 0 : 2 * BEAT_R), seq = chords.length === 1 ? SEQ_P : SEQ_P.slice(0, 8);
        arp(hb, cc, seq, 0.04, { oct: true }); pad(hb, cc, 0.026, chords.length === 1 ? BAR_R + 0.2 : 2 * BEAT_R + 0.2);
      });
      lead(bt, LEAD_PAYOFF[b - 16], { vol: 0.078, chorus: 6, double: 12 });
      [91, 95, 98].forEach((m, k) => bell(B.real, bt + k * 0.07, m - (b === 17 ? 5 : 0), { vol: 0.03, len: 1.4, pan: (k - 1) * 0.4 }));
    } else { // close: the last chord, the drums stop, a few sparkles dissolve
      kick(bt, 0.25); crash(bt, 0.09);
      tone(B.real, bt, BAR_R * 1.3, mtof(c.bass), { wave: 'tri', steps: 16, vol: 0.26, a: 0.01, d: 0.3, s: 0.7, r: 1.0 });
      tone(B.real, bt, BAR_R * 1.3, mtof(c.bass - 12), { wave: 'sine', vol: 0.12, a: 0.02, d: 0.4, s: 0.6, r: 1.0 });
      pad(bt, c, 0.034, BAR_R * 1.3, 1.2);
      lead(bt, LEAD_PAYOFF[2], { vol: 0.07, chorus: 6, double: 12, r: 1.0 });
      [79, 83, 86, 91, 95, 98].forEach((m, k) => tone(B.realArp, bt + 0.25 + k * BEAT_R / 2, BEAT_R * 0.5, mtof(m), { wave: 'pulse', duty: 0.125, vol: 0.03 * (1 - k / 7), pan: Math.sin(k) * 0.5, a: 0.002, d: 0.08, s: 0.15, r: 0.2 }));
      bell(B.real, bt + 0.05, 91, { vol: 0.045, len: 2.2 });
    }
  }
  // ---- UI sound effects from real events ----
  const ev = realEvents.filter((e) => e && typeof e.t === 'number' && typeof e.type === 'string').map((e) => ({ ...e, t: RE0 + e.t })).concat(E.pix_events || []);
  const known = new Set(['board_snap', 'click', 'type_note', 'submit', 'fold', 'agent_inset', 'all_clear']);
  ev.forEach((e, idx) => {
    if (!known.has(e.type)) { console.warn('unknown real event type ignored:', e.type); return; }
    const t = e.t;
    if (t >= TOTAL) return;
    seed(800 + idx * 7 + e.type.length);
    switch (e.type) {
      case 'board_snap': { // fast ascending stagger of soft ticks
        const nT = 12;
        for (let k = 0; k < nT; k++) {
          const tt = t + k * 0.04, m = 84 + Math.round(k * 0.9) * 1;
          tone(B.sfx, tt, 0.018, mtof(m), { wave: 'tri', vol: 0.05, pan: -0.6 + 1.2 * k / (nT - 1), a: 0.001, d: 0.012, s: 0.2, r: 0.015 });
          noise(B.sfx, tt, 0.012, { type: 'bp', f0: 3500 + k * 150, q: 2, tau: 0.004, vol: 0.05, pan: -0.6 + 1.2 * k / (nT - 1) });
        }
        break;
      }
      case 'click':
        noise(B.sfx, t, 0.03, { type: 'bp', f0: 2600, q: 2, tau: 0.007, vol: 0.14 });
        tone(B.sfx, t, 0.03, 1250, { wave: 'sine', slide: -5, vol: 0.06, a: 0.001, d: 0.02, s: 0, r: 0.01 });
        tone(B.sfx, t + 0.045, 0.02, 700, { wave: 'sine', vol: 0.025, a: 0.001, d: 0.015, s: 0, r: 0.01 });
        break;
      case 'type_note': {
        let tt = t;
        for (let k = 0; k < 9; k++) {
          noise(B.sfx, tt, 0.025, { type: 'bp', f0: 3000 + rnd() * 1500, q: 2.2, tau: 0.005, vol: 0.05 + 0.03 * rnd(), pan: -0.1 + rnd() * 0.2 });
          tone(B.sfx, tt, 0.012, 230 + rnd() * 50, { wave: 'sine', slide: -8, vol: 0.02, a: 0.001, d: 0.01, s: 0, r: 0.01 });
          tt += 0.06 + rnd() * 0.09;
        }
        noise(B.sfx, tt + 0.05, 0.05, { type: 'bp', f0: 2200, q: 2, tau: 0.012, vol: 0.06 }); // return key
        break;
      }
      case 'submit': // confirm chime: rising pair then a bright chord
        bell(B.sfx, t, 79, { vol: 0.11, len: 0.5 });
        bell(B.sfx, t + 0.09, 83, { vol: 0.11, len: 0.5 });
        [86, 91, 95].forEach((m, k) => bell(B.sfx, t + 0.18, m, { vol: 0.09, len: 1.1 + k * 0.1, pan: (k - 1) * 0.3 }));
        tone(B.sfx, t, 0.1, 196, { wave: 'sine', slide: 5, vol: 0.08, a: 0.002, d: 0.08, s: 0, r: 0.05 });
        break;
      case 'fold': // paper-fold swoosh + crinkle
        noise(B.sfx, t, 0.34, { type: 'bp', f0: 4200, f1: 900, q: 1.1, vol: 0.12, pan: -0.3, pan1: 0.3, env: (u) => Math.sin(Math.PI * u ** 0.7) });
        for (let k = 0; k < 4; k++) noise(B.sfx, t + 0.05 + k * 0.055 + rnd() * 0.02, 0.02, { type: 'hp', f0: 4500, crush: 2, tau: 0.006, vol: 0.05, pan: (rnd() - 0.5) });
        tone(B.sfx, t + 0.3, 0.08, 330, { wave: 'sine', slide: -6, vol: 0.05, a: 0.002, d: 0.06, s: 0, r: 0.03 });
        break;
      case 'agent_inset': // two-note message received
        bell(B.sfx, t, 83, { vol: 0.1, len: 0.45, pan: 0.3 });
        bell(B.sfx, t + 0.14, 88, { vol: 0.11, len: 0.8, pan: 0.3 });
        break;
      case 'all_clear': { // resolved major shimmer
        [55, 62, 67, 71, 74, 79].forEach((m, k) => {
          tone(B.sfx, t + k * 0.05, 2.6, mtof(m + 12), { wave: 'tri', vol: 0.05, a: 0.12, d: 0.5, s: 0.6, r: 1.6, chorus: 8, am: 6, amDepth: 0.25, pan: (k - 2.5) * 0.25 });
        });
        [91, 95, 98, 103].forEach((m, k) => bell(B.sfx, t + 0.25 + k * 0.1, m, { vol: 0.05, len: 1.6 }));
        tone(B.sfx, t, 2.2, mtof(43), { wave: 'sine', vol: 0.12, a: 0.06, d: 0.5, s: 0.6, r: 1.2 });
        break;
      }
    }
  });
})();

// ======================================================================
// SECTION 7: endcard sting (85 - 91)
// ======================================================================
(function endcard() {
  seed(901);
  const t = E.endcard_sting;
  tone(B.sting, t, 0.9, mtof(43), { wave: 'tri', steps: 16, vol: 0.25, a: 0.01, d: 0.3, s: 0.6, r: 1.6 });
  [55, 62, 67, 71, 74, 81].forEach((m, k) => {
    tone(B.sting, t + k * 0.045, 1.4, mtof(m + 12), { wave: 'pulse', duty: 0.25, vol: 0.045, a: 0.004, d: 0.4, s: 0.35, r: 2.2, chorus: 7, lp: 4200, pan: (k - 2.5) * 0.25 });
  });
  [91, 95, 98].forEach((m, k) => bell(B.sting, t + 0.35 + k * 0.12, m, { vol: 0.07, len: 2.4, pan: (k - 1) * 0.4 }));
  tone(B.sting, t, 0.15, 98, { wave: 'sine', slide: -12, vol: 0.2, a: 0.001, d: 0.1, s: 0, r: 0.05 });
})();

// ======================================================================
// MIX
// ======================================================================
// delays into parent buses
pingpong(B.tensArp, B.tens, BEAT_T * 0.75, 0.45, 0.5, 2500);
pingpong(B.themeArp, B.theme, BEAT_L * 0.75, 0.42, 0.5, 3200);
pingpong(B.realArp, B.real, BEAT_R * 0.75, 0.38, 0.4, 5000);

// tension: phone dip, cold lowpass that opens as the flood arrives
applyGain(B.tens, [[0, 1], [T_END - 0.3, 1], [T_END + 0.25, 0.06], [E.code_flood - 0.1, 0.06], [E.code_flood + 0.6, 1], [E.flash - 0.02, 1], [E.flash + 0.02, 0]]);
lowpassVar(B.tens, [[0, 1100], [T_END, 2800], [T_END + 0.3, 600], [E.code_flood, 700], [E.code_flood + 1, 2200], [S.crt.end, 4500], [E.flash, 9000]]);
reverb(B.tens, { room: 0.72, damp: 0.6, wet: 0.1 });
applyGain(B.tens, [[0, 1], [E.flash + 0.05, 1], [E.flash + 0.2, 0.0], [TOTAL, 0]]);

// theme: gentle LPF, fades into the zoom, ends before the real board
applyGain(B.theme, [[0, 1], [S.walk.end - 0.5, 1], [S.zoom.end - 0.3, 0], [TOTAL, 0]]);
lowpassFixed(B.theme, 5200);
reverb(B.theme, { room: 0.88, damp: 0.45, wet: 0.24 });

// real: fade in at the dissolve, gentle fade out with the picture
{ const tIn = Math.max(R0 - 0.05, G0 - 0.2), tClose = G0 + 18 * BAR_R; applyGain(B.real, [[0, 0], [tIn, 0], [tIn + 0.5, 1], [tClose + 1.5, 1], [Math.min(R1 + 0.3, tClose + 3.6), 0], [TOTAL, 0]]); }
reverb(B.real, { room: 0.8, damp: 0.4, wet: 0.14 });

// sfx: hard duck right after the flash for the "sudden silence"
reverb(B.sfx, { room: 0.78, damp: 0.5, wet: 0.16 });
applyGain(B.sfx, [[0, 1], [E.flash + 0.28, 1], [E.flash + 0.4, 0.03], [E.loft_hum_start + 0.6, 0.03], [E.loft_hum_start + 0.9, 1], [TOTAL, 1]]);
reverb(B.sting, { room: 0.9, damp: 0.4, wet: 0.35 });

const mix = newBus();
const TRIM = { tens: 1.9, theme: 1.0, real: 1.7, sfx: 1, sting: 1.1 }; // per-section balance
for (const k of Object.keys(TRIM)) addInto(mix, B[k], TRIM[k]);

// ---------- master: loudness-targeted gain, lookahead limiter, fade ----------
function kWeight(x) {
  const f0a = 1681.974450955533, G = 3.999843853973347, Qa = 0.7071752369554196;
  let K = Math.tan(Math.PI * f0a / SR); const Vh = 10 ** (G / 20), Vb = Vh ** 0.4996667741545416;
  let a0 = 1 + K / Qa + K * K;
  const b = [(Vh + Vb * K / Qa + K * K) / a0, 2 * (K * K - Vh) / a0, (Vh - Vb * K / Qa + K * K) / a0];
  const a = [2 * (K * K - 1) / a0, (1 - K / Qa + K * K) / a0];
  const f0b = 38.13547087602444, Qb = 0.5003270373238773; K = Math.tan(Math.PI * f0b / SR); a0 = 1 + K / Qb + K * K;
  const b2 = [1, -2, 1], a2 = [2 * (K * K - 1) / a0, (1 - K / Qb + K * K) / a0];
  const y = new Float32Array(x.length);
  let x1 = 0, x2 = 0, y1 = 0, y2 = 0;
  for (let i = 0; i < x.length; i++) { const v = b[0] * x[i] + b[1] * x1 + b[2] * x2 - a[0] * y1 - a[1] * y2; x2 = x1; x1 = x[i]; y2 = y1; y1 = v; y[i] = v; }
  let p1 = 0, p2 = 0, q1 = 0, q2 = 0;
  for (let i = 0; i < x.length; i++) { const v = b2[0] * y[i] + b2[1] * p1 + b2[2] * p2 - a2[0] * q1 - a2[1] * q2; p2 = p1; p1 = y[i]; q2 = q1; q1 = v; y[i] = v; }
  return y;
}
function blockLoudness(kl, kr) { // 400 ms blocks, 100 ms hop -> array of mean-square sums
  const bl = Math.round(0.4 * SR), hop = Math.round(0.1 * SR), out = [];
  const cl = new Float64Array(kl.length + 1), cr = new Float64Array(kl.length + 1);
  for (let i = 0; i < kl.length; i++) { cl[i + 1] = cl[i] + kl[i] * kl[i]; cr[i + 1] = cr[i] + kl[i] * 0 + kr[i] * kr[i]; }
  for (let s = 0; s + bl <= kl.length; s += hop) out.push(((cl[s + bl] - cl[s]) + (cr[s + bl] - cr[s])) / bl);
  return out;
}
const lufs = (z) => -0.691 + 10 * Math.log10(z);
function integrated(kl, kr) {
  const z = blockLoudness(kl, kr);
  const abs = z.filter((v) => lufs(v) > -70);
  if (!abs.length) return -Infinity;
  const rel = lufs(abs.reduce((a, b) => a + b, 0) / abs.length) - 10;
  const g = abs.filter((v) => lufs(v) > rel);
  return lufs(g.reduce((a, b) => a + b, 0) / g.length);
}
function truePeak(L, R) { // 4x oversample with a windowed-sinc polyphase
  const taps = 12, ph = 4, h = [];
  for (let p = 0; p < ph; p++) { const row = []; for (let k = -taps / 2 + 1; k <= taps / 2; k++) { const x = k - p / ph; const s = x === 0 ? 1 : Math.sin(Math.PI * x) / (Math.PI * x); const w = 0.5 + 0.5 * Math.cos(Math.PI * x / (taps / 2 + 1)); row.push(s * w); } h.push(row); }
  let pk = 0;
  for (const ch of [L, R]) for (let i = taps; i < ch.length - taps; i++) {
    for (let p = 1; p < ph; p++) { let v = 0; const row = h[p]; for (let k = 0; k < taps; k++) v += row[k] * ch[i + k - taps / 2 + 1]; if (Math.abs(v) > pk) pk = Math.abs(v); }
    if (Math.abs(ch[i]) > pk) pk = Math.abs(ch[i]);
  }
  return pk;
}
function limit(L, R, ceil) {
  const LA = Math.round(0.003 * SR), rel = Math.exp(-1 / (0.12 * SR));
  const need = new Float32Array(N);
  for (let i = 0; i < N; i++) { const p = Math.max(Math.abs(L[i]), Math.abs(R[i])); need[i] = p > ceil ? ceil / p : 1; }
  // sliding minimum over LA, then moving average over LA (never exceeds need), then release smoothing
  const mn = new Float32Array(N);
  for (let i = 0; i < N; i++) { let m = 1; const e = Math.min(N - 1, i + LA); for (let j = i; j <= e; j++) if (need[j] < m) m = need[j]; mn[i] = m; }
  let acc = 0; const g = new Float32Array(N);
  for (let i = 0; i < N; i++) { acc += mn[i]; if (i >= LA) acc -= mn[i - LA]; g[i] = acc / Math.min(i + 1, LA); }
  // g[i] is the average of mn over [i-LA+1, i]; shift by LA/2 so the dip is centred on the peak
  let r = 1;
  const outL = new Float32Array(N), outR = new Float32Array(N);
  const sh = Math.floor(LA / 2);
  for (let i = 0; i < N; i++) {
    const ge = g[Math.min(N - 1, i + sh)];
    r = Math.min(ge, 1 - (1 - r) * rel);
    outL[i] = L[i] * r; outR[i] = R[i] * r;
  }
  return [outL, outR];
}
function fadeEnd(L, R) { const f0 = Math.round((TOTAL - 0.6) * SR); for (let i = f0; i < N; i++) { const g = Math.max(0, 1 - (i - f0) / (N - f0)); L[i] *= g * g; R[i] *= g * g; } }

// high-pass the sum a touch (DC / sub rumble) and fade the very end
(function dcBlock() { const c = 1 - Math.exp(-TAU * 22 / SR); let a = 0, b = 0; for (let i = 0; i < N; i++) { a += c * (mix.L[i] - a); mix.L[i] -= a; b += c * (mix.R[i] - b); mix.R[i] -= b; } })();
fadeEnd(mix.L, mix.R);

let gain = 0.5, outL, outR, measured = 0;
for (let it = 0; it < 10; it++) {
  const xl = new Float32Array(N), xr = new Float32Array(N);
  for (let i = 0; i < N; i++) { xl[i] = mix.L[i] * gain; xr[i] = mix.R[i] * gain; }
  [outL, outR] = limit(xl, xr, CEIL);
  measured = integrated(kWeight(outL), kWeight(outR));
  if (Math.abs(measured - TARGET_LUFS) < 0.1) break;
  gain *= 10 ** ((TARGET_LUFS - measured) / 20);
}
let tp = truePeak(outL, outR);
if (20 * Math.log10(tp) > -1.7) { const g = 10 ** ((-1.9 - 20 * Math.log10(tp)) / 20); for (let i = 0; i < N; i++) { outL[i] *= g; outR[i] *= g; } tp *= g; measured = integrated(kWeight(outL), kWeight(outR)); }

// per-scene loudness (rough, mean-square K-weighted) for sanity
const kl = kWeight(outL), kr = kWeight(outR);
const sceneRep = TL.scenes.map((s) => {
  let acc = 0, n = 0; const a = Math.round(s.start * SR), b = Math.min(N, Math.round(s.end * SR));
  for (let i = a; i < b; i++) { acc += kl[i] * kl[i] + kr[i] * kr[i]; n++; }
  return `${s.id.padEnd(8)} ${s.start.toFixed(1).padStart(5)}-${s.end.toFixed(1).padEnd(5)} ${lufs(acc / n).toFixed(1)} LUFS(mean)`;
});

// ---------- write wav (16-bit, TPDF dither, seeded) ----------
const outDir = path.join(root, 'out', 'audio');
fs.mkdirSync(outDir, { recursive: true });
const wavPath = path.join(outDir, 'mix.wav');
seed(4242);
const buf = Buffer.alloc(44 + N * 4);
buf.write('RIFF', 0); buf.writeUInt32LE(36 + N * 4, 4); buf.write('WAVEfmt ', 8); buf.writeUInt32LE(16, 16);
buf.writeUInt16LE(1, 20); buf.writeUInt16LE(2, 22); buf.writeUInt32LE(SR, 24); buf.writeUInt32LE(SR * 4, 28); buf.writeUInt16LE(4, 32); buf.writeUInt16LE(16, 34);
buf.write('data', 36); buf.writeUInt32LE(N * 4, 40);
const q = (x) => clamp(Math.round(x * 32767 + (rnd() - rnd())), -32768, 32767);
for (let i = 0; i < N; i++) { buf.writeInt16LE(q(outL[i]), 44 + i * 4); buf.writeInt16LE(q(outR[i]), 46 + i * 4); }
fs.writeFileSync(wavPath, buf);

const m4a = path.join(outDir, 'mix.m4a');
const ff = spawnSync('ffmpeg', ['-y', '-v', 'error', '-i', wavPath, '-c:a', 'aac', '-b:a', '192k', m4a], { env: { ...process.env, PATH: process.env.PATH + ':/opt/homebrew/bin' } });
console.log(`real events from: ${realSource} (${realEvents.length})`);
console.log(`wrote ${path.relative(root, wavPath)}  ${(N / SR).toFixed(3)}s  ${ff.status === 0 ? 'and mix.m4a' : 'm4a FAILED (ffmpeg missing?)'}`);
console.log(`integrated ~${measured.toFixed(2)} LUFS (internal BS.1770 estimate), true peak ~${(20 * Math.log10(tp)).toFixed(2)} dBTP, master gain ${gain.toFixed(3)}`);
console.log(sceneRep.join('\n'));
