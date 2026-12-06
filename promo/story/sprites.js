// Characters. Two looks of one hero: the worker (before) and the coat (after). Original designs.
const SK = '#d8b8a0', SKD = '#a88870', SKL = '#ecd0b8';

function officeFront(x, m) {
  const r = (a, b, w, h, c) => R(x, a, b, w, h, c);
  r(9, 40, 4, 14, '#2a2a30'); r(15, 40, 4, 14, '#222228'); r(8, 52, 6, 3, '#0a0a0c'); r(14, 52, 6, 3, '#0a0a0c');
  r(7, 16, 14, 26, '#6a6e66'); r(16, 16, 5, 26, '#52564e'); r(12, 16, 4, 3, '#e8e8e0'); r(13, 17, 2, 14, '#14141a'); r(11, 16, 1, 6, '#8a8e86'); r(17, 16, 1, 6, '#8a8e86');
  r(4, 18, 4, 18, '#6a6e66'); r(20, 18, 4, 18, '#52564e'); r(4, 35, 4, 3, SK); r(20, 35, 4, 3, SKD);
  disc(x, 14, 9, 6, 7, SK); r(17, 5, 3, 9, SKD); r(8, 2, 12, 4, '#16120e'); r(8, 3, 2, 6, '#16120e'); r(19, 3, 2, 6, '#16120e');
  if (m === 'stress') { r(10, 9, 3, 3, '#fff'); r(16, 9, 3, 3, '#fff'); r(11, 10, 1, 2, '#14100c'); r(17, 10, 1, 2, '#14100c'); r(9, 7, 4, 1, '#16120e'); r(16, 7, 4, 1, '#16120e'); r(13, 15, 3, 3, '#4a1c1c'); }
  else { r(10, 10, 2, 1, '#14100c'); r(17, 10, 2, 1, '#14100c'); r(13, 15, 3, 1, '#6a3a3a'); }
}
// seen from behind, at a desk: head, ears, collar, shoulders; f = typing frame 0..3
function officeBack(x, f, sweat) {
  const r = (a, b, w, h, c) => R(x, a, b, w, h, c);
  disc(x, 30, 44, 30, 16, '#262a30'); r(0, 30, 60, 16, '#262a30'); r(4, 30, 52, 2, '#363a42');
  r(20, 14, 20, 6, '#d8b8a0'); disc(x, 30, 12, 12, 12, '#1a1410'); r(18, 8, 24, 4, '#241c14'); r(14, 10, 3, 6, SK); r(43, 10, 3, 6, SKD); r(22, 18, 16, 4, SKD);
  r(26, 5, 3, 1, '#3a2c20'); r(33, 7, 2, 1, '#3a2c20');
  const o = [0, 2, 0, -2][f & 3];
  r(6, 36 + o, 8, 5, '#2e3238'); r(46, 36 - o, 8, 5, '#2e3238');
  if (sweat) { r(12, 14, 2, 3, '#7cc4ff'); r(46, 20, 2, 3, '#7cc4ff'); }
}
function officeTop(x, f) {
  const r = (a, b, w, h, c) => R(x, a, b, w, h, c);
  disc(x, 30, 34, 30, 20, '#3a4048'); r(0, 14, 60, 22, '#3a4048'); r(6, 16, 48, 2, '#566068');
  disc(x, 30, 12, 11, 11, '#241c14'); r(24, 4, 6, 2, '#4a3a2c'); r(24, 5, 12, 3, '#241c14'); r(23, 16, 14, 3, '#201814'); r(18, 10, 3, 5, SKD); r(39, 10, 3, 5, SKD);
  const o = [0, 2, 0, -2][f & 3];
  r(8, -6 + o, 10, 14, '#4a5058'); r(42, -6 - o, 10, 14, '#4a5058'); r(10, -10 + o, 6, 5, SK); r(44, -10 - o, 6, 5, SK);
}
// the hero after: long coat, high collar, small dark glasses
function coatFront(x, m) {
  const r = (a, b, w, h, c) => R(x, a, b, w, h, c);
  r(10, 42, 4, 12, '#08090a'); r(15, 42, 4, 12, '#060707'); r(9, 52, 6, 3, '#020202'); r(14, 52, 6, 3, '#020202'); r(9, 52, 6, 1, '#6a6a6a'); r(14, 52, 6, 1, '#6a6a6a');
  r(6, 16, 16, 32, '#0a0b0c'); r(3, 36, 22, 14, '#0a0b0c'); r(1, 46, 26, 5, '#080909'); r(13, 22, 2, 28, '#040505'); r(15, 16, 7, 34, '#070808'); r(6, 16, 3, 34, '#121416');
  for (let i = 0; i < 8; i++) r(11, 19 + i * 3, 1, 1, '#2a2e30');
  r(8, 11, 12, 8, '#101214'); r(8, 11, 12, 2, '#181a1c');
  r(3, 18, 4, 20, '#0a0b0c'); r(21, 18, 4, 20, '#070808'); r(3, 37, 4, 3, SK); r(21, 37, 4, 3, SKD);
  r(6, 16, 1, 34, '#3dff8a'); r(3, 36, 1, 14, '#3dff8a');
  disc(x, 14, 8, 6, 7, SK); r(17, 4, 3, 9, SKD); r(8, 0, 12, 4, '#08080a'); r(8, 1, 2, 6, '#08080a');
  r(8, 7, 5, 3, '#040404'); r(15, 7, 5, 3, '#040404'); r(13, 8, 2, 1, '#040404'); r(9, 7, 2, 1, '#3dff8a'); r(16, 7, 2, 1, '#3dff8a');
  if (m === 'read') { r(12, 13, 4, 1, '#6a3a3a'); } else r(12, 13, 4, 1, '#6a3a3a');
}
// side view walk, facing right. f = frame 0..3, phase drives the swing
function coatSide(x, f) {
  const r = (a, b, w, h, c) => R(x, a, b, w, h, c);
  const p = f / 4 * Math.PI * 2, s = Math.sin(p), s2 = Math.sin(p + Math.PI);
  // legs: near leg (darker) and far leg, scissoring
  const leg = (hx, hy, fx, fy, c1, c2) => { poly(x, [[hx - 3, hy], [hx + 3, hy], [fx + 3, fy], [fx - 3, fy]], c1); r(fx - 4, fy, 9, 3, c2); r(fx - 4, fy, 9, 1, '#6a6a6a'); };
  leg(18, 44, 18 + s * 9, 57, '#08090a', '#020202');
  leg(18, 44, 18 + s2 * 9, 57 - (s2 > 0 ? 2 : 0), '#060707', '#020202');
  // coat tail flows back, ripples with the cycle
  const sw = Math.sin(p + 1) * 3;
  poly(x, [[10, 20], [22, 20], [24, 46], [20, 58], [4 - sw, 60], [2 - sw * 1.4, 54], [8, 40]], '#0a0b0c');
  poly(x, [[10, 30], [4 - sw, 56], [10, 54]], '#121416');
  r(10, 20, 12, 28, '#0a0b0c'); r(20, 22, 2, 28, '#3dff8a');
  r(11, 13, 10, 8, '#101214'); r(11, 13, 10, 2, '#181a1c'); // collar
  for (let i = 0; i < 6; i++) r(21, 24 + i * 4, 1, 1, '#2a2e30');
  // arm: far arm behind, near arm swings
  const ax = 16 + s2 * 6; poly(x, [[14, 22], [18, 22], [ax + 2, 40], [ax - 2, 40]], '#08090a'); r(ax - 2, 40, 4, 3, SKD);
  const bx = 16 + s * 6; poly(x, [[14, 22], [19, 22], [bx + 3, 40], [bx - 2, 40]], '#0c0d0e'); r(bx - 2, 40, 5, 3, SK);
  // head
  disc(x, 18, 9, 5.5, 6.5, SK); r(12, 3, 9, 5, '#08080a'); r(11, 4, 3, 8, '#08080a');
  r(19, 7, 6, 3, '#040404'); r(23, 7, 1, 1, '#3dff8a'); r(24, 10, 2, 2, SK); r(22, 13, 3, 1, '#6a3a3a');
}
function coatSideSprite(f) { return sprite('coatSide' + (f & 3), 32, 62, x => coatSide(x, f & 3), '#0a0a0a'); }
function bigFace(x, cx, cy, ex, light) {
  // ex: {look:[dx,dy], wide:0..1, brow:0..1}
  const r = (a, b, w, h, c) => R(x, cx + a, cy + b, w, h, c);
  disc(x, cx, cy + 4, 31, 38, '#b89478'); disc(x, cx, cy + 6, 28, 35, '#d8b8a0');
  r(-30, -8, 6, 14, '#a88870'); r(24, -8, 6, 14, '#a88870');
  disc(x, cx, cy - 22, 31, 20, '#1a1410'); r(-29, -22, 58, 6, '#1a1410'); r(-22, -30, 44, 5, '#2a2018');
  r(-26, -18, 8, 14, '#1a1410'); r(18, -18, 8, 14, '#1a1410');
  const w = ex.wide || 0, bz = ex.brow || 0;
  r(-20, -12 - bz * 4, 16, 3, '#1a1410'); r(4, -12 - bz * 4, 16, 3, '#1a1410');
  [-12, 12].forEach(o => {
    r(o - 7, -6, 14, 8 + w * 4, '#f4f4ee'); r(o - 7, -6, 14, 2, '#c8b8a8');
    r(o - 3 + (ex.look?.[0] || 0), -4 + (ex.look?.[1] || 0), 6, 6 + w * 2, '#3a2c20'); r(o - 2 + (ex.look?.[0] || 0), -3 + (ex.look?.[1] || 0), 2, 2, '#fff');
  });
  r(-3, 4, 6, 12, '#c0a088'); r(-5, 14, 10, 3, '#a88870');
  r(-9, 26, 18, ex.mouth ? 6 : 2, ex.mouth ? '#4a1c1c' : '#8a5a50');
  if (light) { x.globalAlpha = .28; for (let yy = 8; yy < 44; yy++) for (let xx = -26; xx < 26; xx++) if ((xx + yy) % 2 === 0) { x.fillStyle = light; x.fillRect(cx + xx, cy + yy, 1, 1); } x.globalAlpha = 1; }
}
