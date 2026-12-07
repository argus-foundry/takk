// The "try the board" demo. The real Decide page runs in the frame with a fake
// server (site/demo/demo.js). When both answers are sent, this shows what each
// agent receives, then turns the board into the chosen theme.
'use strict';
(() => {
  const stage = document.querySelector('.demo-stage');
  if (!stage) return;
  const frame = stage.querySelector('.demo-frame');
  const panes = stage.querySelector('.demo-panes');
  const logs = [...panes.querySelectorAll('.term-body')];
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
      await wait(entry[0] === 'out' ? 375 : 260);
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
      panes.hidden = true;
      stage.dataset.phase = 'end';
      end.hidden = false;
    }
  }

  async function finish(sent, id) {
    skip.hidden = true;
    await wait(450);
    if (id !== run) return;
    const lines = script(sent);
    logs.forEach(log => log.replaceChildren());
    panes.hidden = false;
    stage.dataset.phase = 'agents';
    await wait(250);
    await Promise.all([type(logs[0], lines[0], id), wait(175).then(() => type(logs[1], lines[1], id))]);
    await wait(800);
    if (id !== run) return;
    // The terminals close over the board, then the board turns into the theme.
    stage.dataset.phase = 'theme';
    await wait(450);
    if (id !== run) return;
    panes.hidden = true;
    await transform(sent.choice, id);
    if (id !== run) return;
    stage.dataset.phase = 'end';
    end.hidden = false;
    end.querySelector('button').focus({ preventScroll: true });
  }

  // The board blurs and dims, takes on the new theme at its faintest, then
  // comes back into focus in it (site.css). Colours are not blended, since
  // themes with gradient text or buttons pass through unreadable states. With
  // reduced motion the theme simply changes.
  async function transform(choice, id) {
    if (reduce.matches) { demo()?.setTheme(choice); return; }
    stage.classList.add('morphing');
    await wait(500);
    if (id !== run) return;
    demo()?.setTheme(choice);
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    stage.classList.remove('morphing');
    await wait(1000);
  }

  function reset() {
    run++;
    finale = false;
    stage.classList.remove('morphing');
    stage.dataset.phase = 'board';
    panes.hidden = true; end.hidden = true;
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
