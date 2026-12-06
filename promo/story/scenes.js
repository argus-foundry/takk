// The story scenes. Each draws into S (320x180) as a pure function of scene time t and global time g.
const TLN = () => window.TL;
const typing = g => TLN().events.typing_bursts.some(([a, b]) => g >= a && g <= b);
const GREEN = '#3dff8a';
const O = '#0a0a0a';

function screenLines(x, a, b, w, h, c, n, tick) {
  for (let k = 0; k < n; k++) { const y = b + k * 3; if (y > b + h) break; R(x, a, y, 3 + Math.floor(hr(a, k, tick) * (w - 6)), 1, c); }
}
function crt(x, a, b, w, h, gc = GREEN, al = .18) {
  R(x, a, b, w, h, '#b8b196'); R(x, a, b, w, 2, '#e0dac0'); R(x, a + w - 3, b, 3, h, '#908a74'); R(x, a + 3, b + 3, w - 6, h - 8, '#04100a');
  glow(x, a + w / 2, b + h / 2, w * .8, gc, al, .7);
}
function popup(x, a, b, k) { // k 0..1 pop-in
  const s = k < .34 ? .5 : k < .67 ? .8 : 1, w = Math.round(18 * s), h = Math.round(11 * s);
  R(x, a, b, w, h, '#1a0606'); R(x, a, b, w, 2, '#ff5a5a'); R(x, a, b + h - 1, w, 1, '#ff5a5a'); R(x, a, b, 1, h, '#ff5a5a'); R(x, a + w - 1, b, 1, h, '#ff5a5a');
  if (s === 1) pt(x, '?', a + 7, b + 3, '#ffb0b0');
}

/* ---------- 1. overhead desk ---------- */
function deskBase() {
  return cached('deskBase', () => {
    const c = mk(W, H), x = c.getContext('2d');
    R(x, 0, 0, W, H, '#17120e'); for (let y = 0; y < H; y += 9) { R(x, 0, y, W, 1, '#0f0b08'); for (let i = 0; i < 5; i++) R(x, hr(y, i, 1) * W | 0, y, 1, 9, '#0f0b08'); }
    R(x, 26, 42, 268, 52, '#2b3132'); R(x, 26, 92, 268, 3, '#171c1d'); R(x, 26, 42, 268, 1, '#3a4244');
    R(x, 124, 70, 72, 12, '#b9b29a'); for (let i = 0; i < 14; i++) { R(x, 127 + i * 5, 72, 3, 2, '#8a846e'); R(x, 127 + i * 5, 76, 3, 2, '#8a846e'); }
    disc(x, 40, 60, 6, 6, '#cfd6dc'); disc(x, 40, 60, 1.5, 1.5, '#17120e'); disc(x, 70, 72, 5, 5, '#cfd6dc'); disc(x, 70, 72, 1.2, 1.2, '#17120e');
    R(x, 20, 66, 16, 10, '#d8d8c8'); R(x, 258, 50, 16, 12, '#d8d8c8'); R(x, 260, 52, 10, 1, '#8a8a78'); R(x, 266, 66, 12, 18, '#0a0a0c');
    disc(x, 292, 62, 6, 6, '#cfcfc8'); disc(x, 292, 62, 4, 4, '#3a2410');
    line(x, 60, 70, 10, 100, '#0a0a0c'); line(x, 100, 72, 60, 130, '#c8c8c0'); line(x, 230, 72, 300, 120, '#0a0a0c'); line(x, 150, 90, 130, 150, '#0a0a0c');
    R(x, 6, 6, 70, 8, '#5a1a14'); line(x, 40, 14, 60, 44, '#2a2a2a');
    return c;
  });
}
function sceneDesk(S, t, g) {
  S.drawImage(deskBase(), 0, 0);
  const ty = typing(g), tick = ty ? Math.floor(t * 9) : 0;
  [[56, 40], [140, 30], [224, 40]].forEach(([a, b], i) => {
    R(S, a + 8, b - 12, 26, 14, '#b8b196'); R(S, a, b, 42, 30, '#cfc8ac'); R(S, a, b, 42, 3, '#e8e2c8'); R(S, a + 39, b, 3, 30, '#a8a288');
    poly(S, [[a + 4, b + 28], [a + 38, b + 28], [a + 44, b + 42], [a - 2, b + 42]], '#2a8a54'); poly(S, [[a + 6, b + 30], [a + 36, b + 30], [a + 40, b + 40], [a + 2, b + 40]], GREEN);
    screenLines(S, a + 8, b + 31, 26, 8, '#0a3a20', 3, tick + i * 3);
    glow(S, a + 21, b + 46, 42, GREEN, .26 + .04 * Math.sin(t * 13 + i), .4);
  });
  // phone with blinking LED
  const led = (g % 1) < .5; R(S, 270, 68, 3, 1, led ? '#ff3030' : '#4a1010'); if (led) glow(S, 271, 69, 8, '#ff3030', .5, 1);
  // steam off the mug
  for (let i = 0; i < 4; i++) { const k = (t * .8 + i * .25) % 1; R(S, 292 + Math.sin(k * 6 + i) * 2, 56 - k * 16, 1, 2, `rgba(220,230,220,${.5 * (1 - k)})`); }
  const f = ty ? Math.floor(t * 8) : 0, bob = ty ? Math.round(Math.sin(t * 9) * 1) : 0;
  const sp = sprite('officeTop' + (f & 3), 62, 64, x => { x.translate(1, 14); officeTop(x, f); }, '#2a8a54');
  S.drawImage(sp, 129, 72 + bob);
  return { zoom: 1 + t / 6 * .16, cx: 160, cy: 92 };
}

/* ---------- 2. cubicle farm ---------- */
function cubicleBase() {
  return cached('cubBase', () => {
    const c = mk(W, H), x = c.getContext('2d');
    R(x, 0, 0, W, H, '#2e3a35'); R(x, 0, 0, W, 30, '#4a5a52');
    for (let k = 0; k < 5; k++) {
      const y0 = 44 + k * 22, h = 14 + k * 8, w = 34 + k * 14;
      for (let i = -1; i < 12; i++) {
        const xx = i * (w + 6) - ((k * 13) % w);
        R(x, xx, y0, w, h, '#6a7c74'); R(x, xx, y0, w, 2, '#8a9c94'); R(x, xx + w - 2, y0, 2, h, '#4a5a54'); R(x, xx + 2, y0 + 4 + k, w - 6, h - 6, '#566860');
        R(x, xx + w * .35, y0 + h * .35, w * .28, h * .3, '#cfc8ac'); R(x, xx + w * .38, y0 + h * .4, w * .22, h * .18, '#0a1a12');
      }
    }
    R(x, 0, 150, W, 30, '#3a4640'); R(x, 60, 100, 200, 60, '#566860'); R(x, 60, 100, 200, 3, '#8a9c94');
    R(x, 196, 120, 40, 34, '#cfc8ac'); R(x, 200, 124, 32, 22, '#04100a'); R(x, 70, 138, 160, 3, '#2a3a32');
    return c;
  });
}
function sceneCubicle(S, t, g) {
  S.drawImage(cubicleBase(), 0, 0);
  for (let r = 0; r < 3; r++) for (let i = 0; i < 8; i++) {
    const w = 30 + r * 16, xx = -10 + i * (w + 22) - r * 10, y = 4 + r * 10, flick = r === 1 && i === 3 && ((t * 2.2) % 1 < .12);
    R(S, xx, y, w, 4 + r, flick ? '#6a8a74' : '#f4fff4'); if (!flick) glow(S, xx + w / 2, y + 3, w * .8, '#cfffe0', .18, .4);
  }
  // distant workers, tiny heads that bob; a few ? bubbles pop up in the rows
  for (let k = 0; k < 4; k++) {
    const y0 = 44 + k * 22, h = 14 + k * 8, w = 34 + k * 14;
    for (let i = 0; i < 9; i++) {
      const xx = i * (w + 6) - ((k * 13) % w), hd = Math.round(Math.sin(t * 6 + i * 2 + k) * .8);
      if (k < 3 && hr(i, k, 5) < .55) { disc(S, xx + w * .2, y0 + h * .5 + hd, 2 + k * .5, 2.4 + k * .5, '#0e1410'); }
      if (hr(i, k, 9) < .22 && ((t * .6 + hr(i, k, 3) * 4) % 4) < 1.3) pt(S, '?', xx + w * .5, y0 - 3, '#cfe8d8');
    }
  }
  const mon = Math.floor(t * 8);
  screenLines(S, 203, 127, 26, 16, GREEN, 5, mon); glow(S, 216, 138, 44, GREEN, .2, .7);
  const bob = typing(g) ? Math.round(Math.sin(t * 9)) : 0;
  S.drawImage(sprite('officeFrontC', 30, 58, x => officeFront(x, 'calm')), 150, 98 + bob);
  R(S, 100, 134, 120, 26, '#3a4a42'); R(S, 100, 134, 120, 2, '#6a7c74');
  const k = ease(clamp(t / 5)); return { zoom: lerp(1.6, 1, k), cx: lerp(180, 160, k), cy: lerp(120, 90, k) };
}

/* ---------- 3. three screens, over the shoulder ---------- */
function sceneScreens(S, t, g) {
  R(S, 0, 0, W, H, '#070a08');
  const blips = TLN().events.popup_blips, n = blips.filter(b => g >= b).length;
  const hot = g > 20.6 ? '#ff4d4d' : g > 17.4 ? '#ffb347' : GREEN;
  const tick = Math.floor(t * (g > 17 ? 14 : 9));
  [[2, 36, 84, 70], [102, 20, 116, 84], [234, 36, 84, 70]].forEach(([a, b, w, h], m) => {
    crt(S, a, b, w, h, hot, .2); screenLines(S, a + 8, b + 8, w - 16, h - 18, g > 20.6 ? '#a83030' : g > 17.4 ? '#b87a20' : '#2ad06a', Math.floor(h / 3.5), tick + m * 11);
  });
  blips.forEach((tb, i) => {
    if (g < tb) return; const m = i % 3, [a, b, w, h] = [[2, 36, 84, 70], [102, 20, 116, 84], [234, 36, 84, 70]][m];
    popup(S, a + 8 + Math.floor(hr(i, m, 1) * (w - 34)), b + 10 + Math.floor(hr(i, m, 2) * (h - 34)), (g - tb) / .25);
  });
  R(S, 140, 21, 60, 9, '#05100a'); pt(S, 'OPEN', 144, 22, '#7a9a8a'); pt(S, String(n), 176, 22, hot, 1);
  R(S, 96, 112, 132, 6, '#2b3132'); R(S, 126, 106, 72, 8, '#b9b29a'); R(S, 0, 130, W, 50, '#0a0e0c');
  const f = Math.floor(t * (g > 17 ? 12 : 8)), sweat = g > 18.2;
  S.drawImage(sprite('officeBack' + (f & 3) + sweat, 60, 52, x => officeBack(x, f, sweat), '#2a6a44'), 130, 112 + Math.round(Math.sin(t * (g > 17 ? 16 : 10)) * 1));
  if (sweat) { const k = (t * 1.6) % 1; R(S, 142, 120 + k * 14, 2, 3, '#7cc4ff'); }
  glow(S, 160, 60, 150, hot, .08, .5);
  const z = 1 + t / 12 * .16, sh = g > 21.4 ? 1 : 0;
  return { zoom: z, cx: 160 + (sh ? Math.round((hr(Math.floor(g * 30), 1) - .5) * 3) : 0), cy: 92 + (sh ? Math.round((hr(Math.floor(g * 30), 2) - .5) * 3) : 0) };
}

/* ---------- 4. the phone ---------- */
function scenePhone(S, t, g) {
  grad(S, 0, H, '#38483f', '#1a241f'); R(S, 160, 0, 160, 14, '#6a7a70'); glow(S, 260, 10, 50, '#cfffe0', .2, .4);
  const startle = g > 26.0, w = startle ? clamp((g - 26.0) / .15) : 0;
  const face = cached('faceBg', () => mk(W, H));
  const fx = face.getContext('2d'); fx.clearRect(0, 0, W, H);
  bigFace(fx, 236, 62, { look: startle ? [0, 0] : [-4, 4], wide: w, brow: w, mouth: startle }, '#9fe8b8');
  S.drawImage(face, 0, 0);
  S.fillStyle = 'rgba(20,30,24,.45)'; for (let y = 0; y < H; y += 1) for (let xx = 160; xx < W; xx++) if ((xx + y) % 2 === 0 && hr(xx, y, 1) < 1) S.fillRect(xx, y, 1, 1);
  let sx = 0, sy = 0, buzzing = false;
  TLN().events.phone_buzz.forEach(tb => { const d = g - tb; if (d >= 0 && d < .6) { buzzing = true; sx = Math.round((hr(Math.floor(g * 30), 1) - .5) * 4); sy = Math.round((hr(Math.floor(g * 30), 2) - .5) * 3); } });
  S.save(); S.translate(sx, sy);
  R(S, 86, 22, 5, 34, '#0a0c0c'); rr(S, 70, 52, 64, 118, '#16181a'); rr(S, 74, 56, 56, 50, '#0a0c0c');
  const on = buzzing || g > 26.8 || (g % 1.2) < .2; R(S, 78, 60, 48, 42, on ? '#9fe8b8' : '#2a4a38'); if (on) R(S, 78, 60, 48, 3, '#cfffe0');
  if (g > 27.1) ptc(S, '14', 102, 72, '#10402a', 4); else pt(S, '?', 96, 68, '#0a2a1a', 5);
  for (let r2 = 0; r2 < 4; r2++) for (let c2 = 0; c2 < 3; c2++) R(S, 82 + c2 * 14, 112 + r2 * 10, 10, 6, '#3a3e40');
  for (let i = 0; i < 4; i++) { const fy = 108 + i * 15; rr(S, 126, fy, 36, 13, i % 2 ? '#c8a080' : '#d0a888'); R(S, 126, fy + 11, 36, 2, '#a88268'); R(S, 150, fy + 2, 2, 1, '#e8c8a8'); }
  rr(S, 118, 140, 18, 40, '#b8967a'); rr(S, 56, 120, 18, 14, '#d0a888'); rr(S, 52, 128, 22, 40, '#c8a080'); R(S, 54, 132, 2, 8, '#e8c8a8');
  S.restore();
  if (buzzing) for (let i = 0; i < 3; i++) { line(S, 64 - i * 6, 66 + i * 10, 52 - i * 6, 60 + i * 10, '#cfffe0'); line(S, 142 + i * 6, 66 + i * 10, 154 + i * 6, 60 + i * 10, '#cfffe0'); }
  glow(S, 102, 80, 70, '#9fe8b8', on ? .24 : .1, .8);
  return { zoom: 1 + t / 5 * .18, cx: 140, cy: 90 };
}

/* ---------- 5+6. the screen turns to code, the title appears, and we fly into the letters ---------- */
const TITLE = 'TAKK BOARD INSTALLED', LAYERS = 16;
function mixHex(a, b, t) { const A = hexRGB(a), B = hexRGB(b); return `rgb(${A.map((v, i) => Math.round(v + (B[i] - v) * t)).join(',')})`; }
function rain(S, tt, cols, rows, dim) {
  const flood = tt - .4;
  for (let c = 0; c < cols; c++) {
    const age = flood - hr(c, 1, 1) * 1.1; if (age < 0) continue;
    const head = age * (10 + hr(c, 2, 2) * 12), len = 5 + hr(c, 3, 3) * 6;
    for (let r = 0; r < rows; r++) {
      const d = head - r, settled = age > 1.6;
      if (!settled && (d < 0 || d > len)) continue;
      const a = settled ? .18 + hr(c, r, 9) * .4 : clamp(1 - d / len) * .85 + .15;
      const ch = String(Math.floor(hr(c, r, Math.floor(tt * (settled ? 5 : 8))) * 10));
      pt(S, ch, 5 + c * 13, 4 + r * 12, !settled && d < 1 ? `rgba(232,255,240,${dim})` : `rgba(100,255,160,${a * dim})`, 1);
    }
  }
}
function titleTunnel(S, tt) {
  // world: letters on a plane, cell = 2 units, centred on the gap between BOARD and INSTALLED; the camera flies in at that gap
  const p = clamp((tt - 2.2) / 7.7), sc = Math.exp(Math.log(900) * Math.pow(p, 1.6)), Z = 1 / sc, dz = .012;
  const fadeIn = clamp((tt - 1.0) / .9);
  const cells = [];
  [...TITLE].forEach((ch, i) => {
    const g = FONT[ch]; if (!g || ch === ' ') return;
    const cx = (i - 10) * 12;
    for (let col = 0; col < 5; col++) for (let row = 0; row < 7; row++) if ((g[col] >> row) & 1) cells.push([cx + (col - 2) * 2, (row - 3) * 2, i]);
  });
  for (let k = LAYERS - 1; k >= 0; k--) {
    const s = 1 / (Z + k * dz), t01 = k / (LAYERS - 1);
    const col = k === 0 ? '#d8ffe8' : k % 2 ? mixHex('#34e07a', '#0a3a20', t01) : mixHex('#1a8a48', '#06210f', t01);
    for (const [X, Y, i] of cells) {
      const al = fadeIn * clamp((tt - 1.0 - i * .04) / .5); if (al <= 0) continue;
      const w = 2 * s, x = 160 + X * s - w / 2, y = 90 + Y * s - w / 2;
      if (x > W || y > H || x + w < 0 || y + w < 0) continue;
      S.globalAlpha = al * (k === 0 ? .9 : 1); S.fillStyle = col; S.fillRect(Math.round(x), Math.round(y), Math.max(1, Math.round(w) + (k ? 1 : 0)), Math.max(1, Math.round(w) + (k ? 1 : 0)));
    }
  }
  S.globalAlpha = 1;
  glow(S, 160, 90, 60 + 80 * p, '#5dff8f', .06 + .22 * p, .6);
  return p;
}
function crtPlane(tt, g) {
  // the monitor face: bezel, glass, digits. Drawn flat at native size, then the camera flies at it.
  const P = cached('crtPlane', () => mk(W, H)), x = P.getContext('2d');
  R(x, 0, 0, W, H, '#020804');
  R(x, 6, 4, 308, 172, '#b8b196'); R(x, 6, 4, 308, 3, '#e0dac0'); R(x, 6, 172, 308, 4, '#908a74'); R(x, 26, 16, 268, 148, '#020804');
  if (tt < .4) { screenLines(x, 36, 26, 230, 120, GREEN, 36, Math.floor(tt * 4)); R(x, 36 + (Math.floor(tt * 3) % 2) * 6, 150, 5, 7, GREEN); }
  rain(x, tt, 24, 13, 1 - .55 * clamp((tt - 1) / 1.2));
  for (let y = 16; y < 164; y += 2) R(x, 26, y, 268, 1, 'rgba(0,0,0,.25)');
  if (Math.abs(g - 23.2) < .08) R(x, 26, 16, 268, 148, 'rgba(255,255,255,.15)');
  return P;
}
function crtShot(S, tt, g) {
  R(S, 0, 0, W, H, '#000');
  const p = clamp((tt - 2.2) / 7.7), sc = Math.exp(Math.log(900) * Math.pow(p, 1.6));
  const P = crtPlane(tt, g), al = 1 - clamp((tt - 6.5) / 2);
  if (al > 0) {
    const sw = W / sc, sh = H / sc; S.globalAlpha = al;
    S.drawImage(P, 160 - sw / 2, 90 - sh / 2, sw, sh, 0, 0, W, H); S.globalAlpha = 1;
  }
  titleTunnel(S, tt);
}
function sceneCrt(S, t, g) { crtShot(S, t, g); return {}; }
function sceneFly(S, t, g) {
  const tt = 5 + t; crtShot(S, tt, g);
  for (let y = 0; y < H; y++) for (let xx = 0; xx < W; xx++) { const e = Math.min(xx, W - 1 - xx) / 52, a = (1 - e) * clamp((tt - 6) / 3); if (a > 0 && a * 1.1 > BAY[y & 3][xx & 3]) { S.fillStyle = '#9dffbd'; S.fillRect(xx, y, 1, 1); } }
  const fl = g - TLN().events.flash;
  if (fl >= 0) { const rad = fl * 700; disc(S, 160, 90, rad * 1.5, rad * .9, '#f4fff8'); if (fl > .3) R(S, 0, 0, W, H, '#f4fff8'); }
  return {};
}

/* ---------- 7. the other side ---------- */
const BOARD_SLOTS = [[76, 28], [76, 56], [138, 28], [138, 56], [138, 84], [200, 28], [200, 56], [76, 84]];
const BOARD_COLORS = ['#c084fc', '#c084fc', '#60a5fa', '#60a5fa', '#60a5fa', '#fbbf24', '#fbbf24', '#c084fc'];
function loftBg(S, t, placed) {
  R(S, 0, 0, W, H, '#020604'); grad(S, 0, H, '#04120a', '#010503');
  const pul = .2 + .04 * Math.sin(t * 2);
  R(S, 66, 10, 188, 110, '#04180e'); R(S, 68, 12, 184, 106, '#06281a'); glow(S, 160, 66, 170, GREEN, pul, .6);
  [['DECIDE', 72, '#c084fc'], ['FYI', 134, '#60a5fa'], ['ACT', 196, '#fbbf24']].forEach(([n, a, c]) => { R(S, a, 16, 56, 98, '#031a0e'); R(S, a, 16, 56, 2, c); pt(S, n, a + 4, 20, c); });
  BOARD_SLOTS.forEach(([a, b], i) => {
    if (i >= placed) return; const c = BOARD_COLORS[i]; R(S, a, b, 48, 22, '#0e3a26'); R(S, a, b, 2, 22, c); R(S, a + 5, b + 5, 30, 2, '#2a8a5a'); R(S, a + 5, b + 11, 22, 2, '#2a8a5a'); R(S, a + 5, b + 16, 14, 2, '#1a5a3a');
  });
  R(S, 0, 120, W, 60, '#03100a'); R(S, 0, 120, W, 1, '#1fb85a'); glow(S, 160, 130, 120, GREEN, .12, .15);
  for (let i = 0; i < 26; i++) { const k = (t * .06 + hr(i, 1)) % 1, a = hr(i, 2) * W + Math.sin(t + i) * 6, b = 130 - k * 130; R(S, a, b, 1, 1, `rgba(150,255,190,${.35 * (1 - Math.abs(k - .5) * 2)})`); }
}
function oldComputer(S, t, pulse) {
  crt(S, 6, 98, 60, 50, GREEN, .3); R(S, 10, 102, 52, 36, '#04100a'); glow(S, 36, 120, 60 + pulse * 20, GREEN, .3 + pulse * .3, .8); R(S, 20, 148, 32, 4, '#908a74');
  screenLines(S, 14, 106, 44, 28, '#2ad06a', 9, Math.floor(t * 6));
}
function cardFly(S, g) {
  TLN().events.cards_fly.forEach((tb, i) => {
    const d = (g - tb) / .95; if (d < 0 || d > 1) return;
    const [ex, ey] = BOARD_SLOTS[i], c = BOARD_COLORS[i], sx = 40, sy = 112;
    for (let k = 6; k >= 0; k--) { const tt = clamp(d - k * .03), a = sx + (ex + 20 - sx) * ease(tt), b = sy + (ey + 10 - sy) * ease(tt) - Math.sin(ease(tt) * Math.PI) * 34; R(S, a, b, Math.max(2, 14 - k * 2), Math.max(2, 9 - k), k ? `rgba(120,255,170,${.22 * (1 - k / 7)})` : c); }
    const a = sx + (ex + 20 - sx) * ease(d), b = sy + (ey + 10 - sy) * ease(d) - Math.sin(ease(d) * Math.PI) * 34;
    R(S, a, b, 14, 9, c); R(S, a + 2, b + 3, 10, 1, '#ffffff99'); R(S, a + 2, b + 5, 6, 1, '#ffffff66'); glow(S, a + 7, b + 4, 14, c, .35, 1);
  });
}
function sceneLoft(S, t, g) {
  const ev = TLN().events.cards_fly, placed = ev.filter(e => g > e + .95).length;
  loftBg(S, t, placed);
  const pulse = Math.max(0, ...ev.map(e => 1 - Math.abs(g - e) / .3)); oldComputer(S, t, clamp(pulse));
  cardFly(S, g);
  const k = ease(clamp(t / 7.5)); R(S, 0, 0, W, H, `rgba(244,255,248,${clamp(1 - t / .9)})`);
  const u = clamp((t - 6.3) / 1.2), z = lerp(lerp(1, 1.12, k), 2.4, easeIn(u));
  return { zoom: z, cx: lerp(lerp(150, 175, k), 160, u), cy: lerp(90, 70, u), ui: clamp((u - .45) / .5) };
}

/* ---------- 8. he walks over and reads one ---------- */
function heroScale2(S, spr, cx, by, flip) { const w = spr.width * 2, h = spr.height * 2; S.drawImage(spr, Math.round(cx - w / 2), Math.round(by - h), w, h); }
function sceneWalk(S, t, g) {
  const ev = TLN().events; loftBg(S, g, BOARD_SLOTS.length);
  oldComputer(S, g, 0);
  // a few cards drift in the air
  for (let i = 0; i < 5; i++) { const a = 60 + i * 50 + Math.sin(g * .8 + i) * 8, b = 40 + Math.cos(g * .7 + i * 2) * 6 + (i % 2) * 20; const c = ['#c084fc', '#60a5fa', '#fbbf24', '#34d399', '#c084fc'][i]; R(S, a, b, 12, 8, c); R(S, a + 2, b + 3, 8, 1, '#ffffff88'); glow(S, a + 6, b + 4, 12, c, .25, 1); }
  const tStop = 5.2, walking = t < tStop, x0 = -30, x1 = 150;
  const hx = walking ? lerp(x0, x1, t / tStop) : x1;
  const feet = 160;
  if (walking) {
    const f = Math.floor(t * 8) & 3, bob = (f & 1) ? -1 : 0;
    S.drawImage(coatSideSprite(f), Math.round(hx - 16), feet - 62 + bob);
    for (let i = 0; i < 3; i++) R(S, hx - 22 - i * 5, feet - 1, 3, 1, `rgba(60,255,138,${.3 - i * .08})`);
  } else {
    const rd = clamp((g - ev.card_take) / .6);
    S.drawImage(sprite('coatF', 30, 58, x => coatFront(x, 'read')), Math.round(hx - 15), feet - 58 - Math.round(Math.sin(g * 2) * .5));
    // the card flies to his hand, then he reads it
    const d = clamp((g - ev.card_take) / .55);
    if (g >= ev.card_take) {
      const a = lerp(200, hx + 4, ease(d)), b = lerp(60, feet - 30, ease(d)) - Math.sin(ease(d) * Math.PI) * 24;
      R(S, a, b, 16, 11, '#fbbf24'); R(S, a + 2, b + 3, 12, 1, '#7a4a00'); R(S, a + 2, b + 6, 8, 1, '#7a4a00'); glow(S, a + 8, b + 5, 18, '#fbbf24', .35, 1);
    }
    if (rd > 0) glow(S, hx + 4, feet - 44, 22, '#fbbf24', .12 * rd, .7);
  }
  glow(S, 166, 172, 40, GREEN, .2, .2); R(S, 0, 160, W, 1, 'rgba(60,255,138,.2)');
  const k = clamp((t - 4.4) / 3.6), wk = clamp(t / tStop);
  const z0 = lerp(1.0, 1.5, ease(wk)), cx0 = lerp(60, hx + 26, ease(wk));
  return { zoom: lerp(z0, 1.65, ease(k)), cx: lerp(cx0, 168, ease(k)), cy: lerp(100, 124, ease(Math.max(wk * .6, k))) };
}

/* ---------- 9. zoom into the card, becoming the real product ---------- */
function pixelDecide(S, t) {
  const K = ['#c084fc', '#60a5fa', '#fbbf24', '#34d399'];
  R(S, 0, 0, W, H, '#0d1117'); R(S, 0, 0, W, 16, '#161b22'); pt(S, 'TAKK', 8, 4, '#e5e7eb', 1); pt(S, 'DECIDE', 40, 4, '#7bff9a', 1);
  const submitted = t >= 8.5;
  const tabs = [['DECIDE', submitted ? 2 : 3], ['FYI', 4], ['ACT', 2], ['TODO', 5]];
  tabs.forEach(([n, base], i) => {
    const t0 = .3 + i * .15; if (t < t0) return;
    const c = Math.min(base, Math.floor((t - t0) / .3) + 1);
    R(S, 110 + i * 56, 3, 52, 10, K[i]); pt(S, n + ' ' + c, 114 + i * 56, 5, '#10121a');
  });
  const rail = [['CHECKOUT', submitted ? 3 : 4], ['MIGRATION', 3], ['DOCS SWEEP', 2], ['PLATFORM', 1]];
  R(S, 0, 16, 84, H - 16, '#10161e');
  rail.forEach(([n, cnt], i) => {
    const t0 = .5 + i * .3, k = easeOut(clamp((t - t0) / .45)); if (k <= 0) return;
    const xx = -80 + 80 * k + 6 - 0, y = 24 + i * 26;
    R(S, xx, y, 72, 20, i === 0 ? '#1f2a38' : '#161d28'); R(S, xx, y, 2, 20, '#c084fc'); pt(S, n, xx + 6, y + 4, '#cbd5e1'); pt(S, String(cnt), xx + 6, y + 13, '#6b7280');
  });
  // cards flowing in from the edges and landing on the rail and the tabs
  for (let k = 0; k < 18; k++) {
    const ts = .1 + k * .11, d = (t - ts) / .9; if (d < 0 || d > 1) continue;
    const side = hr(k, 1) < .5, sx = side ? -10 : 330, sy = 20 + hr(k, 2) * 150;
    const ex = k % 3 === 0 ? 120 + (k % 4) * 56 : 40, ey = k % 3 === 0 ? 8 : 34 + (k % 4) * 26, e = ease(d);
    const a = sx + (ex - sx) * e, b = sy + (ey - sy) * e - Math.sin(e * Math.PI) * 20, c = K[k % 4];
    R(S, a, b, 12, 8, c); R(S, a + 2, b + 3, 8, 1, '#ffffff99'); glow(S, a + 6, b + 4, 12, c, .3, 1);
  }
  if (t < 1.6) return;
  const pw = Math.round(220 * easeOut(clamp((t - 1.6) / .4)));
  if (!submitted) {
    R(S, 92, 22, pw, 130, '#12181f'); if (pw < 220) return;
    const l1 = 'SHIP THE NEW CHECKOUT', l2 = 'BEHIND A FLAG?', n = Math.floor(clamp((t - 2.0) / 1.9) * 35);
    pt(S, l1.slice(0, n), 100, 28, '#e5e7eb', 1); if (n > 21) pt(S, l2.slice(0, n - 21), 100, 38, '#e5e7eb', 1);
    const sel = t >= 5.2, up = k => Math.round((1 - easeOut(clamp((t - k) / .3))) * 10), on = k => t >= k;
    if (on(3.6)) { const y = 52 + up(3.6); R(S, 100, y, 204, 26, sel ? '#34d399' : '#1f2937'); pt(S, 'A  FLAG IT, SHIP FRIDAY', 108, y + 5, sel ? '#06281a' : '#cbd5e1'); pt(S, '* RECOMMENDED', 108, y + 15, sel ? '#0a4a2a' : '#34d399'); if (sel && t < 5.45) R(S, 100, y, 204, 26, 'rgba(255,255,255,.25)'); }
    if (on(3.85)) { const y = 81 + up(3.85); R(S, 100, y, 204, 26, '#1f2937'); pt(S, 'B  HOLD FOR REVIEW', 108, y + 9, '#cbd5e1'); }
    if (on(4.1)) { const y = 110 + up(4.1), note = ['DOUBLE CHECK FOR RACE', 'CONDITIONS BEFORE YOU COMMIT'], full = note.join(' '), nn = Math.floor(clamp((t - 6.0) / 1.6) * full.length), a = Math.min(nn, note[0].length + 1), b = Math.max(0, nn - note[0].length - 1); R(S, 100, y, 204, 25, '#1a222d'); if (nn > 0) { pt(S, note[0].slice(0, a), 108, y + 4, '#e5e7eb'); if (b > 0) pt(S, note[1].slice(0, b), 108, y + 14, '#e5e7eb'); } else pt(S, 'ADD A NOTE...', 108, y + 9, '#6b7280'); if (t > 5.9 && (t * 2.5 | 0) % 2) { const onSecond = b > 0; R(S, 108 + (nn ? ptw((onSecond ? note[1].slice(0, b) : note[0].slice(0, a))) + 2 : 0), y + (nn ? (onSecond ? 13 : 3) : 8), 1, 9, '#e5e7eb'); } }
    if (on(4.3)) { const press = t >= 8.4 && t < 8.5 ? 1 : 0, y = 138 + press; R(S, 238, y, 66, 14, sel ? '#34d399' : '#26303c'); ptc(S, 'SUBMIT', 271, y + 4, sel ? '#06281a' : '#6b7280'); }
    // pointer: A, then the note, then SUBMIT
    const path = [[4.4, 290, 150], [5.1, 196, 66], [5.5, 196, 66], [5.95, 150, 125], [7.7, 150, 125], [8.35, 270, 144], [8.5, 270, 144]];
    if (t >= 4.4) { let px = 290, py = 150; for (let i = 0; i + 1 < path.length; i++) { const [a, ax, ay] = path[i], [b, bx, by] = path[i + 1]; if (t >= a && t <= b) { const u = ease((t - a) / (b - a)); px = ax + (bx - ax) * u; py = ay + (by - ay) * u; } else if (t > b) { px = bx; py = by; } }
      for (let r = 0; r < 9; r++) R(S, px, py + r, Math.max(1, Math.min(r + 1, 9 - r + 1)), 1, '#ffffff'); R(S, px, py, 1, 9, '#000000'); }
  } else {
    R(S, 92, 22, 220, 26, '#0f2a20'); R(S, 92, 22, 220, 1, '#34d399'); R(S, 92, 47, 220, 1, '#34d399'); pt(S, 'ANSWERS SENT', 100, 28, '#34d399', 1); pt(S, 'CHECKOUT: A + NOTE', 100, 38, '#6ee7b7');
    for (let k = 0; k < 2; k++) { const d = clamp((t - 8.5 - k * .15) / .5); if (d <= 0 || d >= 1) continue; const e = ease(d); R(S, 200 + (260 - 200) * e, 36 + (118 - 36) * e - Math.sin(e * Math.PI) * 14, 14, 9, K[3 - k * 3]); }
    const tk = clamp((t - 8.9) / .4), ty = Math.round(180 - 80 * easeOut(tk));
    if (tk > 0) {
      R(S, 128, ty, 184, 61, '#04100a'); R(S, 128, ty, 184, 8, '#1f2a38'); pt(S, 'AGENT-1  CHECKOUT', 134, ty + 1, '#9ad8b0'); R(S, 128, ty, 184, 1, '#34d399');
      const L = ['$ TAKK WAIT', 'ANSWER: A', 'NOTE: DOUBLE CHECK FOR RACE', 'CONDITIONS BEFORE YOU COMMIT', 'AGENT-1 WAKES. CONTINUING...'];
      let n = Math.floor(Math.max(0, t - 9.1) * 75);
      L.forEach((ln, i) => { const m = Math.min(ln.length, n); n -= ln.length; if (m > 0) pt(S, ln.slice(0, m), 134, ty + 12 + i * 9, i === 4 ? '#7bff9a' : '#9ad8b0'); });
      glow(S, 220, ty + 26, 90, '#34d399', .06 + (t > 10.9 ? .06 : 0), .4);
    }
  }
}
function scenePixBoard(S, t, g) { pixelDecide(S, t < 3.7 ? t * 1.405 : t + 1.5); return {}; }
function sceneZoom(S, t, g) {
  const total = 3.8, d = clamp(t / 2.6), z = 1.65 + (16 - 1.65) * easeIn(d);
  // world: the end of the walk scene
  sceneWalk(S, 8 + t, g);
  const cardCx = 162, cardCy = 135;
  const cx = lerp(168, cardCx, easeIn(d)), cy = lerp(124, cardCy, easeIn(d));
  const out = { zoom: Math.min(z, 24), cx, cy };
  if (d >= 1 || z > 8) out.ui = clamp((z - 8) / 6);
  return out;
}

/* ---------- end card ---------- */
function sceneEnd(S, t, g) {
  R(S, 0, 0, W, H, '#020604');
  for (let c = 0; c < 40; c++) { const col = c * 8 + 3, head = (t * (10 + hr(c, 1) * 14) + hr(c, 2) * 200) % 260 - 20; for (let k = 0; k < 8; k++) { const y = head - k * 8; if (y < -8 || y > H) continue; pt(S, String(Math.floor(hr(c, k, Math.floor(t * 4)) * 10)), col, y, `rgba(40,200,100,${.35 - k * .04})`); } }
  const a = clamp((t - .4) / .6);
  // eye: argus logo, drawn from the Argus favicon (green gradient eye)
  const ex = 160, ey = 62;
  if (a > 0) {
    glow(S, ex, ey, 50, GREEN, .25 * a, .8);
    poly(S, [[ex - 34, ey], [ex - 18, ey - 14], [ex, ey - 19], [ex + 18, ey - 14], [ex + 34, ey], [ex + 18, ey + 14], [ex, ey + 19], [ex - 18, ey + 14]], '#34d399');
    poly(S, [[ex - 30, ey], [ex - 16, ey - 11], [ex, ey - 15], [ex + 16, ey - 11], [ex + 30, ey]], '#6ee7b7', .5);
    disc(S, ex, ey, 13, 13, '#064e3b'); disc(S, ex, ey, 8, 8, '#34d399'); R(S, ex - 3, ey - 5, 3, 3, '#fff');
  }
  const sub = ['ANOTHER TOOL FROM ARGUS FOUNDRY', 'WORKS WITH ARGUS / TERMINAL AGENTS / CLAUDE DESKTOP'];
  const tk = 'TAKK', n1 = Math.floor(clamp((t - 1.0) / .6) * tk.length);
  if (n1 > 0) ptc(S, tk.slice(0, n1), 160, 98, '#f5f5f5', 5);
  const n2 = Math.floor(clamp((t - 1.8) / .9) * sub[0].length); if (n2 > 0) pt(S, sub[0].slice(0, n2), 160 - ptw(sub[0]) / 2, 140, '#a7f3d0', 1);
  const n3 = Math.floor(clamp((t - 2.6) / 1.2) * sub[1].length); if (n3 > 0) pt(S, sub[1].slice(0, n3), 160 - ptw(sub[1]) / 2, 154, '#6b8a7a', 1);
  return {};
}
