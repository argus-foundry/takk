// Describe an item's latest authored edit: which fields changed, which body
// lines were added or removed, and how decision options changed. Everything is
// rendered as text so markup in either version cannot run or hide.
globalThis.BoardChanges = (() => {
  const OPTION_PARTS = [['label', 'label'], ['summary', 'summary'], ['upside', 'upside'], ['downside', 'downside']];

  // Lines added and removed between two texts, with unchanged lines kept for context.
  function lineDiff(before, after) {
    const a = String(before || '').split('\n'), b = String(after || '').split('\n');
    if (before === after) return a.map(text => ({ type: 'same', text }));
    if (a.length * b.length > 4_000_000) {
      return [...a.map(text => ({ type: 'del', text })), ...b.map(text => ({ type: 'add', text }))];
    }
    const n = a.length, m = b.length, lcs = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1));
    for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) {
      lcs[i][j] = a[i] === b[j] ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
    }
    const out = [];
    let i = 0, j = 0;
    while (i < n && j < m) {
      if (a[i] === b[j]) { out.push({ type: 'same', text: a[i] }); i++; j++; }
      else if (lcs[i + 1][j] >= lcs[i][j + 1]) out.push({ type: 'del', text: a[i++] });
      else out.push({ type: 'add', text: b[j++] });
    }
    while (i < n) out.push({ type: 'del', text: a[i++] });
    while (j < m) out.push({ type: 'add', text: b[j++] });
    return out;
  }

  function options(value) {
    const shape = value && typeof value === 'object' && !Array.isArray(value) ? value : {};
    return {
      list: Array.isArray(shape.options) ? shape.options.filter(o => o && typeof o.id === 'string') : [],
      recommended: shape.recommended || '', reason: shape.reason || '', requireNote: !!shape.require_alternate_note,
    };
  }

  // Options keyed by ID: added, removed, edited (with the parts that changed), and order.
  function optionDiff(beforeValue, afterValue) {
    const before = options(beforeValue), after = options(afterValue);
    const was = new Map(before.list.map(o => [o.id, o])), now = new Map(after.list.map(o => [o.id, o]));
    const added = after.list.filter(o => !was.has(o.id));
    const removed = before.list.filter(o => !now.has(o.id));
    const edited = after.list.filter(o => was.has(o.id)).map(o => {
      const old = was.get(o.id);
      const parts = OPTION_PARTS.filter(([key]) => (old[key] || '') !== (o[key] || '')).map(([key, name]) => ({ part: name, before: old[key] || '', after: o[key] || '' }));
      return { id: o.id, label: o.label, before: old.label, parts };
    }).filter(o => o.parts.length);
    const common = id => was.has(id) && now.has(id);
    const reordered = before.list.map(o => o.id).filter(common).join('\n') !== after.list.map(o => o.id).filter(common).join('\n');
    const label = (list, id) => list.find(o => o.id === id)?.label || id;
    const recommendation = before.recommended !== after.recommended
      ? { before: before.recommended ? label(before.list, before.recommended) : '', after: after.recommended ? label(after.list, after.recommended) : '' } : null;
    const reason = before.reason !== after.reason ? { before: before.reason, after: after.reason } : null;
    const noteRule = before.requireNote !== after.requireNote ? { before: before.requireNote, after: after.requireNote } : null;
    const order = reordered ? after.list.filter(o => was.has(o.id)).map(o => o.label) : null;
    return { added, removed, edited, order, recommendation, reason, noteRule,
      changed: !!(added.length || removed.length || edited.length || order || recommendation || reason || noteRule) };
  }

  const same = (x, y) => JSON.stringify(x ?? null) === JSON.stringify(y ?? null);
  const show = value => value === undefined || value === null ? '(none)' : typeof value === 'string' ? value : typeof value === 'boolean' ? (value ? 'Yes' : 'No') : JSON.stringify(value);

  // The names of everything that changed, in reading order.
  function summary(change, definition) {
    const { before, after } = change, labels = new Map((definition?.fields || []).map(f => [f.key, f.label || f.key]));
    const out = [];
    if (before.kind !== after.kind) out.push('Kind');
    if (before.subject !== after.subject) out.push('Subject');
    if (before.body !== after.body) out.push('Body');
    const keys = [...new Set([...Object.keys(before.fields || {}), ...Object.keys(after.fields || {})])];
    for (const key of keys) if (!same(before.fields?.[key], after.fields?.[key])) out.push(labels.get(key) || key);
    return out;
  }

  // Render a comparison as text into a container. el(tag, cls, text) builds nodes.
  function render(change, definition, el) {
    const box = el('div', 'change-detail');
    const { before, after } = change;
    const names = summary(change, definition);
    box.append(el('p', 'change-fields', names.length ? 'Changed: ' + names.join(', ') : 'No content changes'));
    box.append(el('p', 'subtle change-scope', `Latest edit: revision ${before.revision} → ${after.revision}`));
    if (before.kind !== after.kind) box.append(pair(el, 'Kind', before.kind, after.kind));
    if (before.subject !== after.subject) box.append(pair(el, 'Subject', before.subject, after.subject));
    if (before.body !== after.body) {
      const section = el('section', 'change-body');
      section.append(el('h4', '', 'Body'));
      const lines = el('div', 'diff-lines');
      const diff = lineDiff(before.body, after.body);
      for (let n = 0; n < diff.length; n++) {
        const line = diff[n];
        if (line.type === 'same') {
          const near = diff.slice(Math.max(0, n - 1), n + 2).some(l => l.type !== 'same');
          if (!near) {
            let run = n;
            while (run < diff.length && diff[run].type === 'same' && !diff.slice(Math.max(0, run - 1), run + 2).some(l => l.type !== 'same')) run++;
            lines.append(el('div', 'diff-line diff-skip', `… ${run - n} unchanged ${run - n === 1 ? 'line' : 'lines'}`));
            n = run - 1;
            continue;
          }
        }
        lines.append(diffLine(el, line));
      }
      section.append(lines);
      box.append(section);
    }
    const keys = [...new Set([...Object.keys(before.fields || {}), ...Object.keys(after.fields || {})])];
    const labels = new Map((definition?.fields || []).map(f => [f.key, f]));
    for (const key of keys) {
      const was = before.fields?.[key], now = after.fields?.[key];
      if (same(was, now)) continue;
      const field = labels.get(key);
      if (field?.type === 'options' || key === 'options' && after.kind === 'decision') box.append(renderOptions(el, field?.label || 'Options', optionDiff(was, now)));
      else box.append(pair(el, field?.label || key, show(was), show(now)));
    }
    return box;
  }

  function diffLine(el, line) {
    const node = el(line.type === 'add' ? 'ins' : line.type === 'del' ? 'del' : 'div', 'diff-line diff-' + line.type);
    const mark = el('span', 'diff-mark', line.type === 'add' ? '+' : line.type === 'del' ? '−' : ' ');
    mark.setAttribute('aria-hidden', 'true');
    const label = el('span', 'visually-hidden', line.type === 'add' ? 'Added: ' : line.type === 'del' ? 'Removed: ' : 'Unchanged: ');
    node.append(mark, label, document.createTextNode(line.text || ' '));
    return node;
  }

  function pair(el, name, was, now) {
    const section = el('section', 'change-pair');
    section.append(el('h4', '', name));
    section.append(diffLine(el, { type: 'del', text: was }), diffLine(el, { type: 'add', text: now }));
    return section;
  }

  function renderOptions(el, name, diff) {
    const section = el('section', 'change-options');
    section.append(el('h4', '', name));
    const list = el('ul', 'change-list');
    const item = (cls, text) => { const li = el('li', cls, text); list.append(li); return li; };
    for (const o of diff.added) item('diff-add', `Added option: ${o.label}`);
    for (const o of diff.removed) item('diff-del', `Removed option: ${o.label}`);
    for (const o of diff.edited) {
      const li = item('diff-edit', `Edited option: ${o.label}`);
      const parts = el('div', 'change-parts');
      for (const part of o.parts) parts.append(pair(el, part.part[0].toUpperCase() + part.part.slice(1), part.before || '(none)', part.after || '(none)'));
      li.append(parts);
    }
    if (diff.order) item('diff-edit', `Order changed: ${diff.order.join(', ')}`);
    if (diff.recommendation) item('diff-edit', `Recommendation: ${diff.recommendation.before || '(none)'} → ${diff.recommendation.after || '(none)'}`);
    if (diff.reason) {
      const li = item('diff-edit', 'Recommendation reason changed');
      li.append(pair(el, 'Reason', diff.reason.before || '(none)', diff.reason.after || '(none)'));
    }
    if (diff.noteRule) item('diff-edit', diff.noteRule.after ? 'A note is now required for an answer other than the recommendation' : 'A note is no longer required for an answer other than the recommendation');
    section.append(list);
    return section;
  }

  return { lineDiff, optionDiff, summary, render };
})();
if (typeof module === 'object') module.exports = globalThis.BoardChanges;
