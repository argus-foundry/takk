// Repeated-segment check for the score: finds stretches of the mix that are a near copy of an earlier stretch.
// No dependencies. Reads a 16-bit PCM WAV (the output of synth.mjs) and prints, for each window, the earlier
// window it matches best and how closely.
//
//   node promo/audio/loopcheck.mjs [mix.wav] [--from=s] [--to=s] [--win=4] [--min-lag=2] [--max=0.9] [--run=3]
//
// Method: log-magnitude spectra (about 65-6400 Hz, 50 ms hop) are pooled to 100 bands, each window of --win seconds is
// one long vector, and its similarity to every earlier window at least --min-lag seconds back is the cosine of the two
// vectors. Chord changes, melody, bass line and drum pattern all show up in that vector, so a bar-length phrase pasted
// again and again scores near 1.0 while a real arrangement scores lower.
// Exit status 1 when --run or more windows in a row score above --max, with a one-line reason.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const args = process.argv.slice(2);
const opt = (n, d) => { const a = args.find(x => x.startsWith(`--${n}=`)); return a ? Number(a.split("=")[1]) : d; };
const file = path.resolve(args.find(a => !a.startsWith("--")) || path.join(HERE, "..", "out", "audio", "mix.wav"));
const WIN = opt("win", 4), MIN_LAG = opt("min-lag", 2), MAX = opt("max", 0.9), RUN = opt("run", 3), FROM = opt("from", 0), TO = opt("to", 1e9);
const fail = m => { console.error("loopcheck failed: " + m); process.exit(2); };

if (!fs.existsSync(file)) fail(`no WAV at ${file} (run node promo/audio/synth.mjs first)`);
const buf = fs.readFileSync(file);
if (buf.toString("ascii", 0, 4) !== "RIFF" || buf.readUInt16LE(34) !== 16) fail("expected a 16-bit PCM WAV");
const ch = buf.readUInt16LE(22), SR = buf.readUInt32LE(24), n = (buf.length - 44) / (2 * ch) | 0;
const mono = new Float64Array(n);
for (let i = 0; i < n; i++) { let s = 0; for (let c = 0; c < ch; c++) s += buf.readInt16LE(44 + (i * ch + c) * 2); mono[i] = s / ch / 32768; }

// ---- spectra
const NFFT = 2048, HOP = Math.round(SR * 0.05), HOPS = HOP / SR;
const win = Float64Array.from({ length: NFFT }, (_, i) => 0.5 - 0.5 * Math.cos(2 * Math.PI * i / NFFT));
function fft(re, im) {
  const N = re.length;
  for (let i = 1, j = 0; i < N; i++) { let bit = N >> 1; for (; j & bit; bit >>= 1) j ^= bit; j ^= bit; if (i < j) { [re[i], re[j]] = [re[j], re[i]]; [im[i], im[j]] = [im[j], im[i]]; } }
  for (let len = 2; len <= N; len <<= 1) {
    const ang = -2 * Math.PI / len, wr = Math.cos(ang), wi = Math.sin(ang);
    for (let i = 0; i < N; i += len) {
      let cr = 1, ci = 0;
      for (let k = 0; k < len / 2; k++) {
        const a = i + k, b = a + len / 2, tr = re[b] * cr - im[b] * ci, ti = re[b] * ci + im[b] * cr;
        re[b] = re[a] - tr; im[b] = im[a] - ti; re[a] += tr; im[a] += ti;
        const nr = cr * wr - ci * wi; ci = cr * wi + ci * wr; cr = nr;
      }
    }
  }
}
const BANDS = 100, LO = 3, PER = 3;   // bins 3..302
const frames = [];
const re = new Float64Array(NFFT), im = new Float64Array(NFFT);
for (let s = 0; s + NFFT <= n; s += HOP) {
  for (let i = 0; i < NFFT; i++) { re[i] = mono[s + i] * win[i]; im[i] = 0; }
  fft(re, im);
  const f = new Float64Array(BANDS);
  for (let b = 0; b < BANDS; b++) { let m = 0; for (let k = 0; k < PER; k++) { const bin = LO + b * PER + k; m += Math.hypot(re[bin], im[bin]); } f[b] = Math.log1p(m / PER * 50); }
  let mean = 0; for (const v of f) mean += v; mean /= BANDS;
  let nrm = 0; for (let b = 0; b < BANDS; b++) { f[b] -= mean; nrm += f[b] * f[b]; }
  nrm = Math.sqrt(nrm) || 1; for (let b = 0; b < BANDS; b++) f[b] /= nrm;
  frames.push(f);
}

// ---- window vectors
const W = Math.round(WIN / HOPS), LAG = Math.round(MIN_LAG / HOPS), T = frames.length - W;
if (T <= LAG) fail(`mix is only ${(n / SR).toFixed(1)} s, too short for ${WIN} s windows`);
const vec = [];
for (let i = 0; i < T; i++) {
  const v = new Float64Array(W * BANDS); let nrm = 0;
  for (let k = 0; k < W; k++) v.set(frames[i + k], k * BANDS);
  for (const x of v) nrm += x * x; nrm = Math.sqrt(nrm) || 1; for (let j = 0; j < v.length; j++) v[j] /= nrm;
  vec.push(v);
}
const dot = (a, b) => { let s = 0; for (let i = 0; i < a.length; i++) s += a[i] * b[i]; return s; };

// ---- report
const rows = [];
for (let t = Math.max(Math.round(FROM / HOPS), LAG); t < Math.min(T, Math.round(TO / HOPS)); t += Math.round(1 / HOPS)) {
  let best = -1, at = 0;
  for (let j = 0; j + LAG <= t; j++) { const c = dot(vec[t], vec[j]); if (c > best) { best = c; at = j; } }
  rows.push({ t: t * HOPS, corr: best, from: at * HOPS });
}
let run = 0, worst = 0, runStart = 0, flagged = null;
for (const r of rows) {
  const hot = r.corr > MAX;
  console.log(`${r.t.toFixed(1).padStart(6)}s  corr ${r.corr.toFixed(3)}  matches ${r.from.toFixed(1).padStart(6)}s (lag ${(r.t - r.from).toFixed(2)}s)${hot ? "  <== near copy" : ""}`);
  if (hot) { if (!run) runStart = r.t; run++; if (run >= RUN && !flagged) flagged = runStart; } else run = 0;
  worst = Math.max(worst, r.corr);
}
console.log(`windows ${WIN}s, min lag ${MIN_LAG}s, threshold ${MAX}: worst ${worst.toFixed(3)} over ${rows.length} windows`);
if (flagged !== null) { console.error(`loopcheck failed: ${RUN}+ windows in a row above ${MAX} starting at ${flagged.toFixed(1)}s; the score repeats itself there`); process.exit(1); }
console.log("loopcheck ok: no stretch of the mix is a near copy of an earlier one");
