// Shared pixel helpers for the story scenes. Everything here is a pure function of time.
const W = 320, H = 180;
const BAY = [[0, 8, 2, 10], [12, 4, 14, 6], [3, 11, 1, 9], [15, 7, 13, 5]].map(r => r.map(v => (v + .5) / 16));
const hexRGB = h => [1, 3, 5].map(i => parseInt(h.substr(i, 2), 16));
const clamp = (v, a = 0, b = 1) => Math.max(a, Math.min(b, v));
const lerp = (a, b, t) => a + (b - a) * t;
const ease = t => t * t * (3 - 2 * t);
const easeIn = t => t * t * t;
const easeOut = t => 1 - Math.pow(1 - t, 3);
// stateless hash noise: same inputs, same number
function hr(a, b = 0, c = 0) {
  let h = (Math.imul(a | 0, 374761393) + Math.imul(b | 0, 668265263) + Math.imul(c | 0, 1274126177)) >>> 0;
  h = Math.imul(h ^ (h >>> 13), 1274126177) >>> 0;
  return ((h ^ (h >>> 16)) >>> 0) / 4294967296;
}
function mk(w, h) { const c = document.createElement('canvas'); c.width = w; c.height = h; const x = c.getContext('2d'); x.imageSmoothingEnabled = false; return c; }
const _cache = new Map();
function cached(key, fn) { if (!_cache.has(key)) _cache.set(key, fn()); return _cache.get(key); }
function R(x, a, b, w, h, c) { x.fillStyle = c; x.fillRect(Math.round(a), Math.round(b), Math.max(0, Math.round(w)), Math.max(0, Math.round(h))); }
function disc(x, cx, cy, rx, ry, col) {
  x.fillStyle = col;
  for (let yy = Math.floor(cy - ry); yy <= Math.ceil(cy + ry); yy++) for (let xx = Math.floor(cx - rx); xx <= Math.ceil(cx + rx); xx++) {
    const dx = (xx + .5 - cx) / rx, dy = (yy + .5 - cy) / ry; if (dx * dx + dy * dy <= 1) x.fillRect(xx, yy, 1, 1);
  }
}
function poly(x, pts, col, al = 1) {
  x.fillStyle = col; x.globalAlpha = al;
  const ys = pts.map(p => p[1]), y0 = Math.floor(Math.min(...ys)), y1 = Math.ceil(Math.max(...ys));
  for (let y = y0; y < y1; y++) {
    const xs = [];
    for (let i = 0; i < pts.length; i++) {
      const [ax, ay] = pts[i], [bx, by] = pts[(i + 1) % pts.length];
      if ((ay <= y + .5 && by > y + .5) || (by <= y + .5 && ay > y + .5)) xs.push(ax + (y + .5 - ay) / (by - ay) * (bx - ax));
    }
    xs.sort((a, b) => a - b);
    for (let i = 0; i + 1 < xs.length; i += 2) x.fillRect(Math.round(xs[i]), y, Math.round(xs[i + 1]) - Math.round(xs[i]), 1);
  }
  x.globalAlpha = 1;
}
function line(x, a, b, c, d, col, al = 1) {
  x.fillStyle = col; x.globalAlpha = al;
  const n = Math.max(1, Math.round(Math.max(Math.abs(c - a), Math.abs(d - b))));
  for (let i = 0; i <= n; i++) x.fillRect(Math.round(a + (c - a) * i / n), Math.round(b + (d - b) * i / n), 1, 1);
  x.globalAlpha = 1;
}
// dithered vertical gradient, cached
function grad(x, y0, y1, c0, c1, x0 = 0, x1 = W) {
  const g = cached(`grad|${y0}|${y1}|${c0}|${c1}|${x0}|${x1}`, () => {
    const c = mk(x1 - x0, y1 - y0), gx = c.getContext('2d');
    for (let y = 0; y < y1 - y0; y++) { const t = y / (y1 - y0); for (let xx = 0; xx < x1 - x0; xx++) { gx.fillStyle = t > BAY[(y + y0) & 3][(xx + x0) & 3] ? c1 : c0; gx.fillRect(xx, y, 1, 1); } }
    return c;
  });
  x.drawImage(g, x0, y0);
}
// dithered radial glow, cached by shape, drawn with alpha
function glow(x, cx, cy, r, col, al = .35, sq = 1) {
  r = Math.round(r);
  const g = cached(`glow|${r}|${col}|${sq}`, () => {
    const w = r * 2 + 2, h = Math.ceil(r * 2 * sq) + 2, c = mk(w, h), gx = c.getContext('2d'); gx.fillStyle = col;
    for (let y = 0; y < h; y++) for (let xx = 0; xx < w; xx++) {
      const d = Math.hypot((xx - w / 2) / r, (y - h / 2) / (r * sq)); if (d < 1 && (1 - d) * (1 - d) * 1.6 > BAY[y & 3][xx & 3]) gx.fillRect(xx, y, 1, 1);
    }
    return c;
  });
  x.globalAlpha = al; x.drawImage(g, Math.round(cx - g.width / 2), Math.round(cy - g.height / 2)); x.globalAlpha = 1;
}
function vignette(x, s = 1.6, k = .4) {
  const v = cached(`vig|${s}|${k}`, () => {
    const c = mk(W, H), vx = c.getContext('2d'); vx.fillStyle = '#000';
    for (let y = 0; y < H; y++) for (let xx = 0; xx < W; xx++) { const d = Math.hypot((xx - 160) / 160, (y - 90) / 90) / 1.35, a = (d - k) * s; if (a > BAY[y & 3][xx & 3]) vx.fillRect(xx, y, 1, 1); }
    return c;
  });
  x.drawImage(v, 0, 0);
}
function grade(x, c = '#9ad8b0') { x.globalCompositeOperation = 'multiply'; x.fillStyle = c; x.fillRect(0, 0, W, H); x.globalCompositeOperation = 'source-over'; }
function grain(x, f, n = 50) {
  for (let i = 0; i < n; i++) { const a = hr(f, i, 1) * W | 0, b = hr(f, i, 2) * H | 0; x.fillStyle = hr(f, i, 3) < .5 ? 'rgba(0,0,0,.35)' : 'rgba(160,255,200,.12)'; x.fillRect(a, b, 1, 1); }
}
function outlined(w, h, fn, col = '#0a0814') {
  const c = mk(w + 2, h + 2), x = c.getContext('2d'); x.save(); x.translate(1, 1); fn(x); x.restore();
  const id = x.getImageData(0, 0, w + 2, h + 2), d = id.data, o = new Uint8ClampedArray(d), hx = hexRGB(col);
  const A = (i, j) => i < 0 || j < 0 || i >= w + 2 || j >= h + 2 ? 0 : d[(j * (w + 2) + i) * 4 + 3];
  for (let j = 0; j < h + 2; j++) for (let i = 0; i < w + 2; i++) if (A(i, j) < 128 && (A(i - 1, j) >= 128 || A(i + 1, j) >= 128 || A(i, j - 1) >= 128 || A(i, j + 1) >= 128)) {
    const k = (j * (w + 2) + i) * 4; o[k] = hx[0]; o[k + 1] = hx[1]; o[k + 2] = hx[2]; o[k + 3] = 255;
  }
  id.data.set(o); x.putImageData(id, 0, 0); return c;
}
function sprite(key, w, h, fn, col) { return cached('spr|' + key, () => outlined(w, h, fn, col)); }

// 5x7 pixel font (classic column-major table), upper case only
const _F = {
  ' ': '0000000000', '!': '00005F0000', '"': '0007000700', '#': '147F147F14', '$': '242A7F2A12', '%': '2313086462', '&': '3649552250', "'": '0005030000',
  '(': '001C224100', ')': '0041221C00', '*': '14083E0814', '+': '08083E0808', ',': '0050300000', '-': '0808080808', '.': '0060600000', '/': '2010080402',
  '0': '3E5149453E', '1': '00427F4000', '2': '4261514946', '3': '2141454B31', '4': '1814127F10', '5': '2745454539', '6': '3C4A494930', '7': '0171090503', '8': '3649494936', '9': '064949291E',
  ':': '0036360000', ';': '0056360000', '<': '0814224100', '=': '1414141414', '>': '0041221408', '?': '0201510906', '@': '324979413E',
  A: '7E1111117E', B: '7F49494936', C: '3E41414122', D: '7F4141221C', E: '7F49494941', F: '7F09090901', G: '3E4149497A', H: '7F0808087F', I: '00417F4100', J: '2040413F01',
  K: '7F08142241', L: '7F40404040', M: '7F020C027F', N: '7F0408107F', O: '3E4141413E', P: '7F09090906', Q: '3E4151215E', R: '7F09192946', S: '4649494931', T: '01017F0101',
  U: '3F4040403F', V: '1F2040201F', W: '3F4038403F', X: '6314081463', Y: '0708700807', Z: '6151494543',
};
const FONT = {}; for (const k in _F) FONT[k] = [0, 1, 2, 3, 4].map(i => parseInt(_F[k].substr(i * 2, 2), 16));
function pt(x, s, a, b, col, k = 1) {
  s = String(s).toUpperCase(); let cx = Math.round(a); b = Math.round(b);
  x.fillStyle = col;
  for (const ch of s) {
    const g = FONT[ch] || FONT['?'];
    for (let i = 0; i < 5; i++) for (let j = 0; j < 7; j++) if ((g[i] >> j) & 1) x.fillRect(cx + i * k, b + j * k, k, k);
    cx += 6 * k;
  }
}
const ptw = (s, k = 1) => String(s).length * 6 * k - k;
function ptc(x, s, cx, b, col, k = 1) { pt(x, s, cx - ptw(s, k) / 2, b, col, k); }
function rr(x, a, b, w, h, c) { x.fillStyle = c; x.fillRect(Math.round(a) + 1, Math.round(b), w - 2, h); x.fillRect(Math.round(a), Math.round(b) + 1, w, h - 2); }

// camera: crop-and-scale the scene canvas S into the screen canvas
function present(ctx, S, cam = {}) {
  const z = cam.zoom || 1, cx = cam.cx ?? 160, cy = cam.cy ?? 90;
  const sw = W / z, sh = H / z;
  const sx = clamp(cx - sw / 2, 0, W - sw), sy = clamp(cy - sh / 2, 0, H - sh);
  ctx.imageSmoothingEnabled = false;
  ctx.drawImage(S, Math.round(sx), Math.round(sy), Math.round(sw), Math.round(sh), 0, 0, W, H);
}
function glitchRows(ctx, f, amount) {
  if (amount <= 0) return;
  const copy = mk(W, H); copy.getContext('2d').drawImage(ctx.canvas, 0, 0);
  const n = Math.round(4 + amount * 14);
  for (let i = 0; i < n; i++) {
    const y = hr(f, i, 7) * H | 0, h = 1 + (hr(f, i, 8) * 10 * amount | 0), dx = Math.round((hr(f, i, 9) - .5) * 40 * amount);
    ctx.drawImage(copy, 0, y, W, h, dx, y, W, h);
  }
  ctx.globalCompositeOperation = 'lighter';
  ctx.globalAlpha = .35 * amount; ctx.drawImage(copy, 2, 0); ctx.globalAlpha = 1;
  ctx.globalCompositeOperation = 'source-over';
}
