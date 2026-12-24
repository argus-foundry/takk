// Adapt the versioned browser API to the Decide page's presentation model.
globalThis.DecideAPI = (() => {
  async function request(path, { method = 'GET', data, csrf, signal } = {}) {
    const headers = { Accept: 'application/json' };
    if (data !== undefined) headers['Content-Type'] = 'application/json';
    if (csrf) headers['X-CSRF-Token'] = csrf;
    const response = await fetch('/api/v1' + path, {
      method, headers, signal, body: data === undefined ? undefined : JSON.stringify(data),
      credentials: 'same-origin', cache: 'no-store', redirect: 'error',
    });
    if (response.status === 204) return null;
    const body = await response.json().catch(() => null);
    if (!response.ok || !body) {
      const status = response.status;
      throw Object.assign(Error(body?.message || 'Could not reach the board. Try again.'), {
        status, definitive: status >= 400 && status < 500, unavailable: status === 403,
      });
    }
    return body;
  }

  // The optional onboarding action a person may mark done; other setup actions close on their own.
  const THEME_CARD = 'Open Settings and try a different theme.';

  function item(raw, definition, setup = raw.author_principal === 'board-setup') {
    const fields = raw.fields || {};
    const kind = definition?.key === raw.kind ? definition : null;
    return {
      ...raw,
      setup,
      definition: kind,
      structured: raw.kind === 'decision' ? fields.options : undefined,
      blocking: fields.blocking === true && !raw.sent_back,
      trigger: fields.trigger,
      trigger_pending: fields.trigger_pending,
      command: fields.command,
      resolution_note: raw.note,
      transitions: (kind?.transitions || []).filter(t => t.from === raw.state && t.roles.includes('human') && (!setup || t.key === 'done' && raw.subject === THEME_CARD || !['start', 'done', 'dropped', 'send_back'].includes(t.key))),
    };
  }

  // The embedding host may configure a task kind and a task-board external-key
  // prefix. Without both, Decide shows no Tasks tab or Tasks group.
  const pageConfig = globalThis.document?.body?.dataset || {};
  const taskKeyPrefix = pageConfig.taskKind && pageConfig.taskKeyPrefix || '';
  const taskKind = taskKeyPrefix && pageConfig.taskKind;
  const taskOwner = key => !!taskKeyPrefix && typeof key === 'string' && key.startsWith(taskKeyPrefix) &&
    /^[1-9]\d*$/.test(key.slice(taskKeyPrefix.length));

  async function readBoard(api, board, { history = false, kind = '' } = {}) {
    for (let attempt = 0; attempt < 3; attempt++) {
      let after = 0, cursor, counts, changed = false;
      const raw = [], definitions = new Map();
      do {
        const query = new URLSearchParams({
          include_deferred: 'true', include_definitions: 'true', limit: '100', after_id: after,
        });
        if (!history) query.set('include_comments', 'true');
        if (history) query.set('include_closed', 'true');
        if (kind) query.set('kind', kind);
        const page = await api('/boards/' + board.id + '/items?' + query);
        if (cursor && cursor !== page.cursor) { changed = true; break; }
        cursor = page.cursor;
        counts = page.counts;
        const comments = page.comments || [];
        raw.push(...(page.items || []).map(i => {
          const sent = comments.filter(c => c.item_id === i.id);
          return sent.length ? { ...i, sent_comments: sent } : i;
        }));
        for (const kind of page.definitions || []) definitions.set(kind.key + '/' + kind.version, kind);
        after = page.next_id;
      } while (after);
      if (!changed) {
        const items = raw.map(i => item(i, definitions.get(i.kind + '/' + i.kind_version)));
        return { role: board.id, items, counts, cursor };
      }
    }
    throw Error('Board changed while loading. Try again.');
  }

  function railOrder(rows) {
    const solo = rows.filter(row => row.task_owner);
    const teams = rows.filter(row => !row.task_owner);
    const byID = new Map(teams.map(row => [row.board_id, row]));
    const children = new Map();
    for (const row of teams) {
      const parent = byID.has(row.parent_board_id) ? row.parent_board_id : 0;
      if (!children.has(parent)) children.set(parent, []);
      children.get(parent).push(row);
    }
    for (const siblings of children.values()) {
      siblings.sort((a, b) => a.sort_order - b.sort_order || a.board_id - b.board_id);
    }
    const ordered = [];
    const pending = [...(children.get(0) || [])].reverse();
    while (pending.length) {
      const row = pending.pop();
      ordered.push(row);
      const nested = children.get(row.board_id) || [];
      for (let index = nested.length - 1; index >= 0; index--) pending.push(nested[index]);
    }
    solo.sort((a, b) => a.name.localeCompare(b.name) || a.board_id - b.board_id);
    return ordered.concat(solo);
  }

  async function snapshot(api) {
    const roster = [], archived = [];
    let after = 0;
    do {
      const page = await api('/boards?limit=100&after_id=' + after);
      for (const board of page.boards || []) {
        // Archived boards leave the rail; Decide lists them for restoring only.
        if (board.hidden) continue;
        if (board.archived) archived.push({ board_id: board.id, name: board.title || board.name });
        else roster.push(board);
      }
      after = page.next_id;
    } while (after);
    const boards = await Promise.all(roster.map(async board => {
      try { return await readBoard(api, board); }
      catch (error) {
        if (error.unavailable) return { role: board.id, unavailable: true, items: [] };
        throw error;
      }
    }));
    const cursors = new Map();
    const rows = [];
    for (const [index, { role, counts, cursor }] of boards.entries()) {
      if (!counts) continue;
      const open = {};
      for (const [kind, count] of Object.entries(counts.by_kind || {})) {
        const tab = category(kind);
        open[tab] = (open[tab] || 0) + count.open;
      }
      const { name, title, parent_board_id, sort_order, mode, external_key } = roster[index];
      const tasks = taskKind ? counts.by_kind?.[taskKind] : undefined;
      const task_owner = taskOwner(external_key);
      rows.push({ board_id: role, name: title || name, parent_board_id: task_owner ? 0 : parent_board_id, sort_order, mode, task_owner, open, external_key,
        tasks: (tasks?.open || 0) + (tasks?.deferred || 0), deferred: counts.deferred - (tasks?.deferred || 0),
        closed: counts.closed - (tasks?.closed || 0), returned: counts.returned || 0 });
      cursors.set(role, cursor);
    }
    return {
      rows: railOrder(rows), cursors,
      archived: archived.sort((a, b) => a.name.localeCompare(b.name) || a.board_id - b.board_id),
      boards: boards.map(({ role, items }) => ({ role, items })),
      unavailable: boards.filter(board => board.unavailable).map(board => board.role),
    };
  }

  const category = kind => taskKind && kind === taskKind ? 'task' : globalThis.BoardDecisions.TABS.slice(0, 4).includes(kind) ? kind : 'other';
  const actionID = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2, '0')).join('');
  const closes = (item, action) => {
    const transition = item.transitions?.find(t => t.key === action);
    return !!item.definition?.states.some(s => s.key === transition?.to && s.terminal);
  };
  const accepted = (sent, result) => result?.receipt?.action_id === sent.action_id &&
    result.item_id === sent.item_id && result.action_id === sent.action_id;
  // A closing action without written feedback has nothing left to deliver.
  const alreadyClosed = (item, sent, result) => closes(item, sent.action) && !sent.note && !sent.annotations?.length && !sent.attachment_ids?.length &&
    result?.outcome === 'closed' && result.item?.terminal && result.item.id === sent.item_id &&
    result.item_id === sent.item_id && result.action_id === sent.action_id;

  return { request, item, readBoard, snapshot, category, taskKind, taskOwner, actionID, closes, accepted, alreadyClosed };
})();
