// Runs the real Decide page on the product site with no server. It answers the
// page's API calls from responses captured from a real service (fixtures.js),
// keeps drafts in memory, blocks the shortcuts for free-text answers (demo.css
// hides their controls), and points a tip at the next step of the tour. The site page around the frame (site/demo-stage.js)
// shows what the agents receive. Not part of the product.
'use strict';
(() => {
  const F = globalThis.DemoFixtures;
  const host = window.parent !== window ? window.parent : null;
  // What the fake server has accepted so far.
  const accepted = { done: false, doneID: '', choice: '', answerID: '' };
  const tell = (event, detail = {}) => host?.postMessage({ source: 'takk-demo', event, ...detail }, location.origin);

  // Keep drafts and the session in memory, so a reload starts the demo afresh
  // and nothing is left in the visitor's browser.
  function memoryStorage() {
    const data = new Map();
    return {
      get length() { return data.size; },
      key: n => [...data.keys()][n] ?? null,
      getItem: key => data.has(String(key)) ? data.get(String(key)) : null,
      setItem: (key, value) => { data.set(String(key), String(value)); },
      removeItem: key => { data.delete(String(key)); },
      clear: () => data.clear(),
    };
  }
  for (const name of ['localStorage', 'sessionStorage']) {
    try { Object.defineProperty(window, name, { value: memoryStorage(), configurable: true }); } catch {}
  }

  // Fixture times count seconds from 2000-01-01; move them to a few minutes ago.
  const shift = Date.now() - 6 * 60 * 1000 - Date.parse('2000-01-01T00:00:00Z');
  const clock = value => JSON.parse(JSON.stringify(value), (key, v) =>
    typeof v === 'string' && v.startsWith('2000-01-01T') ? new Date(Date.parse(v) + shift).toISOString().replace('.000Z', 'Z') : v);
  const reply = (body, status = 200) => new Response(status === 204 ? null : JSON.stringify(clock(body)), {
    status, headers: { 'Content-Type': 'application/json' },
  });
  const refuse = message => reply({ message }, 400);
  const pause = (ms, signal) => new Promise(resolve => {
    const timer = setTimeout(resolve, ms);
    signal?.addEventListener('abort', () => { clearTimeout(timer); resolve(); }, { once: true });
  });

  function snapshot(board, query) {
    let name = `items/${board}/`;
    if (board === 1) name += accepted.done ? 'closed' : 'open';
    else name += accepted.choice ? 'closed/' + accepted.choice : 'open';
    if (query.get('include_closed') === 'true') name += '/history';
    const page = structuredClone(F[name]);
    if (!page) return null;
    const kind = query.get('kind');
    if (kind) page.items = page.items.filter(item => item.kind === kind);
    if (Number(query.get('after_id')) > 0) page.items = [];
    return page;
  }

  function respond(board, actions) {
    const results = actions.map(action => {
      let result;
      if (board === 1 && action.action === 'done') result = F['responses/1'].results[0];
      if (board === 2 && action.action === 'answer') result = F['responses/2/' + action.choice]?.results[0];
      if (!result) {
        return { item_id: action.item_id, action_id: action.action_id, outcome: 'invalid', error: 'This demo takes only the ready-made answers.' };
      }
      result = structuredClone(result);
      result.action_id = action.action_id;
      if (result.receipt) result.receipt.action_id = action.action_id;
      if (board === 1) Object.assign(accepted, { done: true, doneID: action.action_id });
      else Object.assign(accepted, { choice: action.choice, answerID: action.action_id });
      // Both answered: the finale plays over the board, so its tooltips stay
      // hidden from here on (demo.css). Start over reloads the frame.
      if (accepted.done && accepted.choice) document.documentElement.setAttribute('data-demo-done', '');
      return result;
    });
    queueMicrotask(() => tell('sent', { ...accepted }));
    return { results };
  }

  async function serve(method, path, query, body, signal) {
    if (method === 'GET' && path === '/human-sessions/current') return reply(F.session);
    if (method === 'GET' && path === '/boards') return reply(F.boards);
    let match = path.match(/^\/boards\/([12])\/items$/);
    if (method === 'GET' && match) {
      const page = snapshot(Number(match[1]), query);
      return page ? reply(page) : refuse('Not in this demo.');
    }
    match = path.match(/^\/boards\/([12])\/responses$/);
    if (method === 'POST' && match) return reply(respond(Number(match[1]), body?.actions || []));
    if (method === 'GET' && path === '/events') {
      await pause(Math.min(Number(query.get('wait_ms')) || 0, 2000), signal);
      if (signal?.aborted) throw new DOMException('Aborted', 'AbortError');
      return reply({ ...F.events, cursor: query.get('cursor') });
    }
    return refuse('That isn’t part of this demo.');
  }

  const realFetch = window.fetch.bind(window);
  window.fetch = async (input, init = {}) => {
    const url = new URL(typeof input === 'string' ? input : input.url, location.href);
    const at = url.pathname.indexOf('/api/v1/');
    if (at < 0) return realFetch(input, init);
    const path = url.pathname.slice(at + '/api/v1'.length);
    const body = typeof init.body === 'string' ? JSON.parse(init.body) : undefined;
    await pause(120, init.signal);
    return serve((init.method || 'GET').toUpperCase(), path, url.searchParams, body, init.signal);
  };

  // Keys that would open a note, Something else, annotations or a deferral.
  const blockedKeys = new Set(['n', 'a', 'e', 'd', 'c', '3', '4', '5', '6', '7', '8', '9']);
  window.addEventListener('keydown', event => {
    // Cmd+Enter (or Ctrl+Enter) always submits here. Decide lets a focused,
    // collapsed card take Enter first, which is where focus lands after you
    // pick an option, and Shift adds Submit and close, which the demo hides.
    if ((event.metaKey || event.ctrlKey) && event.key === 'Enter' && !event.isComposing) {
      const submit = document.getElementById('submit');
      if (!document.querySelector('dialog[open]') && submit && !submit.disabled) {
        event.preventDefault(); event.stopImmediatePropagation(); submit.click();
      }
      return;
    }
    if (event.target.closest?.('input, textarea, [contenteditable="true"]')) return;
    if (blockedKeys.has(event.key.toLowerCase()) && !event.metaKey && !event.ctrlKey) event.stopImmediatePropagation();
  }, true);

  // The tour: one tip at the next useful step, worked out from what the page
  // shows now, so it follows a visitor who clicks ahead or goes back.
  const $ = selector => document.querySelector(selector);
  const phone = matchMedia('(max-width: 850px)');
  let touring = true, tip = null, target = null, frame = 0, lastStep = '', hovered = null;
  // Decide's own tooltip (#tip) stays hidden while the pointer or focus is on
  // the element the tour tip points at, so only one tip shows (demo.css).
  const overTarget = () => document.documentElement.toggleAttribute('data-demo-over', !!hovered?.closest?.('.demo-target'));
  for (const type of ['pointerover', 'focusin']) addEventListener(type, event => { hovered = event.target; overTarget(); }, true);

  function queued(board) {
    const dot = $(`#desktop-nav .rail-row[data-role="${board}"] .queued-dot`) || $(`#phone-nav .rail-row[data-role="${board}"] .queued-dot`);
    return !!dot && !dot.classList.contains('off');
  }
  function boardLink(board, key, text, detail) {
    if (!phone.matches) return { key, at: `#desktop-nav .rail-row[data-role="${board}"]`, text, detail };
    return { key, at: '#drawer-trigger', text, detail: 'Open the board list' };
  }
  function step() {
    const one = accepted.done ? 'sent' : queued(1) ? 'queued' : 'open';
    const two = accepted.choice ? 'sent' : queued(2) ? 'queued' : 'open';
    if (one === 'sent' && two === 'sent') return null;
    // The phone board list covers the page while it is open.
    if (phone.matches && $('#drawer').open) {
      const want = one === 'open' ? 1 : two === 'open' ? 2 : 0;
      if (!want) return { key: 'close', at: '#drawer-close', text: 'Close the list' };
      return { key: 'board-' + want, at: `#phone-nav .rail-row[data-role="${want}"]`, text: want === 1 ? 'Choose Setup' : 'Choose Appearance' };
    }
    const board = Number($('#main .hero-stat[data-board]')?.dataset.board) || 0;
    const tab = $('[role="tab"][aria-selected="true"]')?.dataset.tab;
    if (one === 'open') {
      if (board !== 1) return boardLink(1, 'board-1', two === 'open' ? 'Start on the Setup board' : 'Now back to Setup');
      if (tab !== 'action') return { key: 'tab-action', at: '[role="tab"][data-tab="action"]', text: 'Open Actions' };
      return { key: 'done', at: '#decision-1 [data-response="done"]', text: 'Click Done', detail: 'The agent hears about it when you submit.' };
    }
    if (two === 'open') {
      if (board !== 2) return boardLink(2, 'board-2', 'Now open the Appearance board');
      if (tab !== 'decision') return { key: 'tab-decision', at: '[role="tab"][data-tab="decision"]', text: 'Open Decisions' };
      return { key: 'choose', at: '#decision-2 .opt:not(.other)', text: 'Choose a theme', detail: 'The agent switches the board to it.' };
    }
    return { key: 'submit', at: '#submit', text: 'Press Submit', detail: 'Each answer goes to its agent.' };
  }

  // The nearest box that scrolls the target: Decide keeps itself one screen
  // tall and scrolls the board inside it.
  function scrollerOf(node) {
    for (let box = node.parentElement; box; box = box.parentElement) {
      const overflow = getComputedStyle(box).overflowY;
      if ((overflow === 'auto' || overflow === 'scroll') && box.scrollHeight > box.clientHeight) return box;
    }
    return document.scrollingElement;
  }

  function place() {
    frame = 0;
    const next = touring ? step() : null;
    const node = next && $(next.at);
    if (node !== target) {
      target?.classList.remove('demo-target');
      target = node;
      node?.classList.add('demo-target');
      overTarget();
    }
    const key = node ? next.key : '';
    const blocked = $('dialog[open]:not(#drawer)');
    if (!node || blocked || !node.getClientRects().length) {
      tip.removeAttribute('data-show'); tip.dataset.step = '';
      if (key !== lastStep) { lastStep = key; tell('step', { step: key }); }
      return;
    }
    // Content scrolls between Decide's sticky header and its queue bar.
    const inDialog = node.closest('dialog[open]');
    const toolbar = $('#main .toolbar');
    const stuck = toolbar && getComputedStyle(toolbar).position === 'sticky' ? toolbar.offsetHeight : 0;
    // A dialog clips what overflows it, so the tip stays inside its box.
    const box = inDialog?.getBoundingClientRect();
    const bandTop = box ? box.top + 8 : Math.max(8, ($('header.bar')?.getBoundingClientRect().bottom || 0) + stuck + 8);
    const queueTop = $('#queue')?.getBoundingClientRect().top || innerHeight;
    const bandBottom = box ? box.bottom - 8 : node.closest('#queue') ? innerHeight - 8 : Math.min(innerHeight, queueTop) - 8;
    if (key !== lastStep) {
      lastStep = key; tell('step', { step: key });
      // Bring a new target into view by scrolling the board inside this frame
      // only; scrollIntoView would scroll the site page too.
      const r = node.getBoundingClientRect();
      if (node.closest('#main') && (r.top < bandTop || r.bottom > bandBottom)) {
        const scroller = scrollerOf(node);
        const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
        scroller?.scrollBy({ top: r.top - bandTop - Math.max(16, (bandBottom - bandTop - r.height) / 3), behavior: reduce ? 'auto' : 'smooth' });
      }
    }
    // Steps can share a key (the board-2 step names the list button, then the
    // row inside the list), so compare the wording too.
    const wording = next.text + '\n' + (next.detail || '');
    if (tip.dataset.step !== next.key || tip.dataset.wording !== wording) {
      tip.dataset.step = next.key;
      tip.dataset.wording = wording;
      tip.replaceChildren(next.text);
      if (next.detail) tip.append(Object.assign(document.createElement('small'), { textContent: next.detail }));
    }
    const layer = inDialog || document.body;
    if (tip.parentNode !== layer) layer.append(tip);
    const r = node.getBoundingClientRect(), w = tip.offsetWidth, h = tip.offsetHeight, gap = 12;
    const clamp = (v, low, high) => Math.max(low, Math.min(high, v));
    const low = !box && node.closest('header.bar, #queue') ? 8 : bandTop, high = (node.closest('header.bar') ? innerHeight - 8 : bandBottom) - h;
    let side = r.bottom + gap <= high ? 'below' : r.top - gap - h >= low ? 'above' : r.top > high ? 'above' : 'below';
    if (node.matches('.rail-row') && r.right + gap + w <= innerWidth - 8) side = 'right';
    let left, top;
    if (side === 'right') {
      left = r.right + gap; top = clamp(r.top + r.height / 2 - h / 2, low, high);
    } else {
      left = clamp(r.left + r.width / 2 - w / 2, 8, innerWidth - w - 8);
      top = clamp(side === 'below' ? r.bottom + gap : r.top - gap - h, low, high);
      tip.style.setProperty('--arrow', clamp(r.left + r.width / 2 - left, 14, w - 14) + 'px');
    }
    tip.dataset.side = side;
    // An open dialog sits in the top layer, so the tip goes inside it,
    // positioned against the dialog's box.
    const origin = inDialog ? inDialog.getBoundingClientRect() : { left: 0, top: 0 };
    tip.style.position = inDialog ? 'absolute' : 'fixed';
    tip.style.transform = `translate(${Math.round(left - origin.left - (inDialog?.clientLeft || 0))}px, ${Math.round(top - origin.top - (inDialog?.clientTop || 0))}px)`;
    tip.dataset.show = '';
  }
  const schedule = () => { if (!frame) frame = requestAnimationFrame(place); };

  document.addEventListener('DOMContentLoaded', () => {
    tip = Object.assign(document.createElement('div'), { className: 'demo-tip' });
    tip.setAttribute('role', 'status');
    document.body.append(tip);
    new MutationObserver(records => {
      if (records.every(record => tip.contains(record.target))) return;
      schedule();
    }).observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['class', 'aria-selected', 'aria-current', 'data-queued', 'open', 'hidden'] });
    addEventListener('scroll', schedule, true);
    addEventListener('resize', schedule);
    phone.addEventListener('change', schedule);
    schedule();
  });

  // Called by the site page around the frame.
  globalThis.TakkDemo = {
    sent: () => ({ ...accepted }),
    skipTour() { touring = false; schedule(); },
    // Switch the board's theme. The page around the frame animates the change.
    setTheme(id) { applyBoardTheme(id); },
  };
})();
