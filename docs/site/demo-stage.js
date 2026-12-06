// The "try the board" demo. The real Decide page runs in the frame with a fake
// server (site/demo/demo.js). When both answers are sent, this shows what each
// agent receives, switches the board to the chosen theme and celebrates.
'use strict';
(() => {
  const stage = document.querySelector('.demo-stage');
  if (!stage) return;
  const frame = stage.querySelector('.demo-frame');
  const panes = stage.querySelector('.demo-panes');
  const logs = [...panes.querySelectorAll('.term-body')];
  const fx = stage.querySelector('.demo-fx');
  const end = stage.querySelector('.demo-end');
  const skip = document.getElementById('demo-skip');
  const reduce = matchMedia('(prefers-reduced-motion: reduce)');
  const wait = ms => new Promise(resolve => setTimeout(resolve, reduce.matches ? Math.min(ms, 150) : ms));
  const WAKE = 'New answers are waiting on the board. Call board_answers to read them, act on them, then acknowledge each handled notice with board_acknowledge.';
  let run = 0, finale = false;

  const demo = () => frame.contentWindow?.TakkDemo;
  const fixtures = () => frame.contentWindow?.DemoFixtures;

  // Fixture times count seconds from 2000-01-01; show them as just now.
  const now = value => typeof value === 'string' && value.startsWith('2000-01-01T') ? new Date().toISOString().replace(/\.\d+Z$/, 'Z') : value;
  // JSON in the field order the service writes, with long parts elided.
  function json(value, order) {
    if (Array.isArray(value)) return '[' + value.map(v => json(v, order)).join(', ') + ']';
    if (value === null || typeof value !== 'object') return JSON.stringify(now(value));
    const parts = (order || Object.keys(value)).filter(k => k in value)
      .map(k => JSON.stringify(k) + ': ' + (k === 'item' ? '{…}' : json(value[k])));
    return '{' + parts.join(', ') + '}';
  }
  const NOTICE = ['id', 'board_id', 'summary', 'feedback', 'at'];
  const FEEDBACK = ['action_id', 'action', 'principal_id', 'actor', 'item_id', 'result'];
  const RECEIPT = ['action_id', 'original_revision', 'action', 'result', 'item', 'choice', 'principal_id', 'actor', 'at'];
  const THEME = ['id', 'name', 'extends', 'tokens'];

  function notice(raw, actionID) {
    const copy = structuredClone(raw);
    for (const f of copy.feedback) f.action_id = actionID;
    const parts = NOTICE.filter(k => k in copy).map(k =>
      '  ' + JSON.stringify(k) + ': ' + (k === 'feedback' ? json(copy[k], FEEDBACK) : json(copy[k])));
    return '{"notices": [{\n' + parts.join(',\n') + '}]}';
  }

  function script(sent) {
    const F = fixtures();
    const choice = sent.choice;
    const receipt = structuredClone(F['receipt/2/' + choice]);
    receipt.action_id = sent.answerID;
    const install = F['theme/' + choice];
    const label = install.output.theme.name.replace(/ board$/, '');
    const ack = '{"acknowledged": 1}';
    return [
      [
        ['user', WAKE],
        ['tool', 'board_answers', '(board_id: 1)'],
        ['out', notice(F['inbox/1'].notices[0], sent.doneID)],
        ['tool', 'board_acknowledge', '(board_id: 1, notice_ids: [1])'],
        ['out', ack],
        ['say', 'Thanks. Setup is confirmed, so I’ll carry on with the rest of the install.'],
      ],
      [
        ['user', WAKE],
        ['tool', 'board_answers', '(board_id: 2)'],
        ['out', notice(F['inbox/2/' + choice].notices[0], sent.answerID)],
        ['tool', 'board_receipt', `(board_id: 2, principal_id: "you", action_id: "${sent.answerID}")`],
        ['out', json(receipt, RECEIPT)],
        ['tool', 'theme_install', `(name: "${install.input.name}", toml: ${JSON.stringify(install.input.toml)}, activate: true)`],
        ['out', '{"theme": ' + json(install.output.theme, THEME) + ', "activated": true}'],
        ['tool', 'board_acknowledge', '(board_id: 2, notice_ids: [2])'],
        ['out', ack],
        ['say', `You picked ${label}. Your board uses it now.`],
      ],
    ];
  }

  function line([type, text, args]) {
    const p = document.createElement('p');
    if (type === 'user') { p.className = 't-user t-wake'; p.textContent = '> ' + text; }
    if (type === 'say') { p.className = 't-say'; p.append(Object.assign(document.createElement('b'), { textContent: '● ' }), text); }
    if (type === 'out') { p.className = 't-out'; p.textContent = '└ ' + text; }
    if (type === 'tool') {
      p.className = 't-tool';
      p.append(Object.assign(document.createElement('b'), { textContent: '● ' }), 'takk · ' + text + ' ',
        Object.assign(document.createElement('span'), { className: 't-dim', textContent: '(MCP)' + args }));
    }
    return p;
  }

  async function type(log, lines, id) {
    for (const entry of lines) {
      if (id !== run) return;
      log.append(line(entry));
      log.scrollTop = log.scrollHeight;
      await wait(entry[0] === 'out' ? 750 : 520);
    }
  }

  // Start the finale once both answers are in, whichever way they were sent
  // (one Submit, a Submit per board, either order, the keyboard). Every
  // message from the frame rechecks what its fake server has accepted, so a
  // missed or partial message cannot leave the demo on "Answers sent".
  function check(message) {
    if (finale) return;
    const sent = demo()?.sent?.() || message;
    if (sent?.done && sent.choice) void play(sent);
  }

  async function play(sent) {
    const id = run;
    finale = true;
    try {
      await finish(sent, id);
    } catch (error) {
      // Never strand the visitor: show the result and the way out.
      console.error('Demo finale failed:', error);
      if (id !== run) return;
      demo()?.setTheme(sent.choice);
      panes.hidden = true; fx.hidden = true;
      stage.dataset.phase = 'end';
      end.hidden = false;
    }
  }

  async function finish(sent, id) {
    skip.hidden = true;
    await wait(900);
    if (id !== run) return;
    const lines = script(sent);
    logs.forEach(log => log.replaceChildren());
    panes.hidden = false;
    stage.dataset.phase = 'agents';
    await wait(500);
    await Promise.all([type(logs[0], lines[0], id), wait(350).then(() => type(logs[1], lines[1], id))]);
    await wait(1600);
    if (id !== run) return;
    stage.dataset.phase = 'theme';
    demo()?.setTheme(sent.choice);
    await wait(500);
    if (id !== run) return;
    panes.hidden = true;
    await wait(500);
    if (id !== run) return;
    await celebrate(id);
    if (id !== run) return;
    stage.dataset.phase = 'end';
    end.hidden = false;
    end.querySelector('button').focus({ preventScroll: true });
  }

  // Falling digits as in the promo, then a burst of confetti, in the board's
  // new colours. With reduced motion, a short calm glow instead.
  async function celebrate(id) {
    const colours = demo()?.colours() || { bg: '#111a17', ink: '#dff7dd', accent: '#b9f58a', kinds: ['#b9f58a'] };
    const box = stage.getBoundingClientRect(), ratio = Math.min(2, devicePixelRatio || 1);
    fx.width = Math.round(box.width * ratio); fx.height = Math.round(box.height * ratio);
    const ctx = fx.getContext('2d');
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    const W = box.width, H = box.height;
    fx.hidden = false;
    if (reduce.matches) {
      fx.style.setProperty('--glow', colours.accent);
      fx.classList.add('calm');
      await new Promise(resolve => setTimeout(resolve, 1200)); // the glow's own length (site.css)
      fx.classList.remove('calm');
      fx.hidden = true;
      return;
    }
    const frameLoop = draw => new Promise(resolve => {
      const start = performance.now();
      const tick = time => {
        if (id !== run) return resolve();
        if (draw((time - start) / 1000) === false) return resolve();
        requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
    });
    const size = W < 500 ? 14 : 17, cols = Math.ceil(W / size);
    const drops = Array.from({ length: cols }, () => ({ delay: Math.random() * .9, speed: 9 + Math.random() * 12, len: 6 + Math.random() * 8, seed: Math.random() * 1000 }));
    const digit = (c, r, t) => String(Math.floor(Math.abs(Math.sin(c * 12.9898 + r * 78.233 + Math.floor(t * 9)) * 43758.5453) % 10));
    ctx.font = `${size}px ui-monospace, SFMono-Regular, Menlo, Consolas, monospace`;
    ctx.textBaseline = 'top';
    const rows = Math.ceil(H / size);
    await frameLoop(t => {
      if (t > 3) return false;
      const veil = Math.min(1, t / .5) * (t > 2.4 ? Math.max(0, (3 - t) / .6) : 1);
      ctx.clearRect(0, 0, W, H);
      ctx.globalAlpha = veil * .82; ctx.fillStyle = colours.bg; ctx.fillRect(0, 0, W, H);
      for (let c = 0; c < cols; c++) {
        const d = drops[c], age = t - d.delay;
        if (age < 0) continue;
        const head = age * d.speed;
        for (let r = Math.max(0, Math.floor(head - d.len)); r <= Math.min(rows, head); r++) {
          const fade = 1 - (head - r) / d.len;
          ctx.globalAlpha = veil * (r === Math.floor(head) ? 1 : .2 + .7 * fade);
          ctx.fillStyle = r === Math.floor(head) ? colours.ink : colours.accent;
          ctx.fillText(digit(c, r + Math.floor(d.seed), t), c * size + 2, r * size);
        }
      }
      ctx.globalAlpha = 1;
    });
    const pieces = Array.from({ length: W < 500 ? 90 : 160 }, (_, n) => {
      const angle = -Math.PI / 2 + (Math.random() - .5) * 1.6, speed = (W < 500 ? 420 : 620) * (.55 + Math.random() * .6);
      return { x: W / 2, y: H * .72, vx: Math.cos(angle) * speed, vy: Math.sin(angle) * speed, spin: Math.random() * 6,
        w: 5 + Math.random() * 6, h: 8 + Math.random() * 8, colour: colours.kinds[n % colours.kinds.length] };
    });
    await frameLoop(t => {
      if (t > 1.9) return false;
      ctx.clearRect(0, 0, W, H);
      ctx.globalAlpha = t > 1.3 ? Math.max(0, (1.9 - t) / .6) : 1;
      for (const p of pieces) {
        const x = p.x + p.vx * t, y = p.y + p.vy * t + 520 * t * t;
        ctx.save(); ctx.translate(x, y); ctx.rotate(p.spin * t); ctx.fillStyle = p.colour;
        ctx.fillRect(-p.w / 2, -p.h / 2, p.w, p.h * Math.abs(Math.cos(p.spin * t * 1.7)) + 2); ctx.restore();
      }
      ctx.globalAlpha = 1;
    });
    ctx.clearRect(0, 0, W, H);
    fx.hidden = true;
  }

  function reset() {
    run++;
    finale = false;
    stage.dataset.phase = 'board';
    panes.hidden = true; end.hidden = true; fx.hidden = true;
    logs.forEach(log => log.replaceChildren());
    skip.hidden = false; skip.disabled = false; skip.textContent = 'Skip tour';
    frame.src = frame.dataset.src;
    frame.focus({ preventScroll: true });
  }

  // Load the board (about 70 kB compressed) only when the visitor nears it.
  const load = () => { if (!frame.getAttribute('src')) frame.src = frame.dataset.src; };
  if ('IntersectionObserver' in window) {
    const near = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) { load(); near.disconnect(); }
    }, { rootMargin: '800px 0px' });
    near.observe(stage);
  } else load();
  addEventListener('message', event => {
    if (event.source !== frame.contentWindow || event.data?.source !== 'takk-demo') return;
    stage.dataset.step = event.data.step ?? stage.dataset.step ?? '';
    check(event.data.event === 'sent' ? event.data : null);
  });
  end.querySelector('button').addEventListener('click', reset);
  skip.addEventListener('click', () => {
    demo()?.skipTour();
    skip.textContent = 'Tour skipped';
    skip.disabled = true;
  });
  // A tour skipped before a reload stays skipped in the new frame.
  frame.addEventListener('load', () => { if (skip.disabled) demo()?.skipTour(); });
})();
