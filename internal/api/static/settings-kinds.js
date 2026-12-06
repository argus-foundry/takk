'use strict';

// The Item types section of Settings. Each change applies immediately through
// /settings/kinds, independently of the page's Save button.
window.SettingsKinds = (() => {
  const intro = 'Item types are the categories agents file items under. Agents receive each type’s guidance when they start a session. Changes here apply right away.';
  const deleteEffect = 'Agents can no longer post it and it is removed from every board. Existing items keep their type and can still be answered and closed.';
  let kinds = [];
  let csrf;
  let section;
  let list;
  let notice;

  function element(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text) node.textContent = text;
    return node;
  }

  function button(label, className, onClick) {
    const node = element('button', className, label);
    node.type = 'button';
    node.addEventListener('click', onClick);
    return node;
  }

  function message(error) {
    return String(error?.message || error).replace(/^invalid board operation: /, '').replace(/^board operation forbidden$/, 'This type cannot be changed here.');
  }

  function idFor(key, part) {
    return 'kind-' + key.replace(/[^a-z0-9_-]/g, '--') + '-' + part;
  }

  function slug(label) {
    return label.toLowerCase().normalize('NFKD').replace(/[̀-ͯ]/g, '')
      .replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40).replace(/-+$/, '');
  }

  async function request(path, method, data) {
    return DecideAPI.request('/settings/kinds' + path, { method, csrf, data });
  }

  function replace(setting) {
    const index = kinds.findIndex(kind => kind.key === setting.key);
    if (index >= 0) kinds[index] = setting;
    else kinds.push(setting);
  }

  // rerender replaces one row and keeps keyboard focus on the same control.
  // Unless the guidance itself was saved, unsaved guidance text is kept.
  function rerender(key, focus) {
    const old = list.querySelector(`[data-key="${CSS.escape(key)}"]`);
    const draft = focus === 'guidance' ? null : old?.querySelector('textarea.kind-guidance');
    const setting = kinds.find(kind => kind.key === key);
    if (!setting) {
      old?.remove();
      return;
    }
    const row = kindRow(setting);
    const hostRow = list.querySelector('[data-origin="host"]');
    if (old) old.replaceWith(row);
    else if (hostRow && setting.origin !== 'host') hostRow.before(row);
    else list.append(row);
    const guidance = row.querySelector('textarea.kind-guidance');
    if (draft && !draft.readOnly && draft.value !== draft.defaultValue && guidance) {
      guidance.value = draft.value;
      guidance.dispatchEvent(new Event('input'));
    }
    if (focus) row.querySelector(`[data-control="${focus}"]`)?.focus();
  }

  function kindRow(setting) {
    const row = element('li', 'kind-row');
    row.dataset.key = setting.key;
    row.dataset.origin = setting.origin;
    const head = element('div', 'kind-head');
    const title = element('div', 'kind-title');
    const heading = element('h3', '', setting.label);
    heading.id = idFor(setting.key, 'label');
    title.append(heading, element('code', 'kind-key', setting.key));
    if (setting.origin === 'builtin') title.append(element('span', 'kind-origin', 'Built-in'));
    if (setting.origin === 'host') title.append(element('span', 'kind-origin', 'Added by the host app'));
    head.append(title);
    const error = element('p', 'hint kind-error');
    error.setAttribute('role', 'alert');
    error.hidden = true;
    const fail = err => {
      error.textContent = message(err);
      error.hidden = false;
    };

    const tools = element('div', 'kind-tools');
    if (setting.origin !== 'host') {
      const toggle = element('label', 'kind-switch');
      const input = element('input');
      input.type = 'checkbox';
      input.setAttribute('role', 'switch');
      input.dataset.control = 'enabled';
      input.checked = setting.enabled;
      input.setAttribute('aria-labelledby', heading.id);
      const state = element('span', 'kind-state', setting.enabled ? 'On' : 'Off');
      state.setAttribute('aria-hidden', 'true');
      input.addEventListener('change', async () => {
        input.disabled = true;
        try {
          replace(await request('/' + setting.key, 'PATCH', { enabled: input.checked }));
          rerender(setting.key, 'enabled');
          notice.textContent = `${setting.label} is ${input.checked ? 'on' : 'off'}.`;
        } catch (err) {
          input.checked = !input.checked;
          input.disabled = false;
          fail(err);
        }
      });
      toggle.append(input, state);
      tools.append(toggle);
    }
    if (setting.origin === 'settings') {
      const remove = button('', 'btn ghost kind-delete', () => confirmDelete(row, setting, remove));
      remove.dataset.control = 'delete';
      remove.setAttribute('aria-label', 'Delete ' + setting.label);
      remove.title = 'Delete type';
      remove.innerHTML = '<svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true" focusable="false"><path fill="currentColor" d="M6 1.5h4l.5 1.5H14v1.5H2V3h3.5L6 1.5zM3.5 5.5h9l-.7 9H4.2l-.7-9zm3 1.5v6h1V7h-1zm2.5 0v6h1V7h-1z"/></svg>';
      tools.append(remove);
    }
    head.append(tools);
    row.append(head);

    const guidanceID = idFor(setting.key, 'guidance');
    const label = element('label', 'kind-guidance-label', 'When and how to use it');
    label.htmlFor = guidanceID;
    const guidance = element('textarea', 'settings-input kind-guidance');
    guidance.id = guidanceID;
    guidance.rows = 3;
    guidance.maxLength = 4096;
    guidance.defaultValue = setting.guidance;
    guidance.dataset.control = 'guidance';
    row.append(label, guidance);

    if (setting.origin === 'host') {
      guidance.readOnly = true;
      const note = element('p', 'subtle kind-note', 'The host app manages this type, so it cannot be changed here.');
      note.id = idFor(setting.key, 'note');
      guidance.setAttribute('aria-describedby', note.id);
      row.append(note, error);
      return row;
    }
    const actions = element('div', 'kind-actions');
    const save = button('Save guidance', 'btn', async () => {
      save.disabled = true;
      try {
        replace(await request('/' + setting.key, 'PATCH', { guidance: guidance.value }));
        rerender(setting.key, 'guidance');
        notice.textContent = `Guidance for ${setting.label} saved.`;
      } catch (err) {
        save.disabled = false;
        fail(err);
      }
    });
    save.dataset.control = 'save';
    save.disabled = true;
    guidance.addEventListener('input', () => {
      save.disabled = guidance.value === setting.guidance || !guidance.value.trim();
      error.hidden = true;
    });
    actions.append(save);
    if (setting.origin === 'builtin') {
      const reset = button('Reset to default', 'btn ghost', async () => {
        reset.disabled = true;
        try {
          replace(await request('/' + setting.key, 'PATCH', { reset_guidance: true }));
          rerender(setting.key, 'guidance');
          notice.textContent = `Guidance for ${setting.label} reset to the default.`;
        } catch (err) {
          reset.disabled = false;
          fail(err);
        }
      });
      reset.dataset.control = 'reset';
      reset.disabled = !setting.customized;
      actions.append(reset);
    }
    row.append(actions, error);
    return row;
  }

  function confirmDelete(row, setting, trigger) {
    if (row.querySelector('.kind-confirm')) return;
    const confirm = element('div', 'kind-confirm');
    confirm.setAttribute('role', 'group');
    const text = element('p', '', `Delete ${setting.label}? ${deleteEffect}`);
    text.id = idFor(setting.key, 'confirm');
    confirm.setAttribute('aria-labelledby', text.id);
    const cancel = button('Cancel', 'btn ghost', () => {
      confirm.remove();
      trigger.focus();
    });
    const remove = button('Delete type', 'btn kind-danger', async () => {
      remove.disabled = cancel.disabled = true;
      try {
        await request('/' + setting.key, 'DELETE');
        kinds = kinds.filter(kind => kind.key !== setting.key);
        const next = row.nextElementSibling || row.previousElementSibling;
        row.remove();
        notice.textContent = `${setting.label} deleted.`;
        (next?.querySelector('textarea') || section.querySelector('.kind-add-open'))?.focus();
      } catch (err) {
        remove.disabled = cancel.disabled = false;
        text.textContent = message(err);
      }
    });
    confirm.addEventListener('keydown', event => {
      if (event.key === 'Escape') cancel.click();
    });
    const actions = element('div', 'kind-actions');
    actions.append(remove, cancel);
    confirm.append(text, actions);
    row.querySelector('.kind-head').after(confirm);
    cancel.focus();
  }

  function addForm() {
    const wrap = element('div', 'kind-add');
    const open = button('Add type', 'btn kind-add-open', () => {
      fieldset.hidden = false;
      open.hidden = true;
      labelInput.focus();
    });
    const fieldset = element('fieldset', 'kind-add-form');
    fieldset.hidden = true;
    fieldset.append(element('legend', '', 'Add type'));
    const field = (text, input, help) => {
      const box = element('div', 'kind-field');
      const label = element('label', '', text);
      label.htmlFor = input.id;
      box.append(label, input);
      if (help) {
        const hint = element('p', 'subtle', help);
        hint.id = input.id + '-help';
        input.setAttribute('aria-describedby', hint.id);
        box.append(hint);
      }
      return box;
    };
    const labelInput = element('input', 'settings-input');
    labelInput.id = 'kind-new-label';
    labelInput.maxLength = 128;
    labelInput.autocomplete = 'off';
    const keyInput = element('input', 'settings-input');
    keyInput.id = 'kind-new-key';
    keyInput.maxLength = 81;
    keyInput.autocomplete = 'off';
    keyInput.spellcheck = false;
    const guidance = element('textarea', 'settings-input');
    guidance.id = 'kind-new-guidance';
    guidance.rows = 3;
    guidance.maxLength = 4096;
    let keyEdited = false;
    labelInput.addEventListener('input', () => {
      if (!keyEdited) keyInput.value = slug(labelInput.value) ? 'local/' + slug(labelInput.value) : '';
    });
    keyInput.addEventListener('input', () => { keyEdited = keyInput.value !== ''; });
    const error = element('p', 'hint kind-error');
    error.setAttribute('role', 'alert');
    error.hidden = true;
    const reset = () => {
      labelInput.value = keyInput.value = guidance.value = '';
      keyEdited = false;
      error.hidden = true;
    };
    const submit = button('Add type', 'btn primary', async () => {
      submit.disabled = true;
      try {
        const setting = await request('', 'POST', { label: labelInput.value, key: keyInput.value, guidance: guidance.value });
        replace(setting);
        rerender(setting.key);
        reset();
        fieldset.hidden = true;
        open.hidden = false;
        notice.textContent = `${setting.label} added. Agents see it in their next session.`;
        list.querySelector(`[data-key="${CSS.escape(setting.key)}"] textarea`)?.focus();
      } catch (err) {
        error.textContent = message(err);
        error.hidden = false;
      } finally {
        submit.disabled = false;
      }
    });
    const cancel = button('Cancel', 'btn ghost', () => {
      reset();
      fieldset.hidden = true;
      open.hidden = false;
      open.focus();
    });
    fieldset.addEventListener('keydown', event => {
      if (event.key === 'Enter' && event.target.tagName === 'INPUT') {
        event.preventDefault();
        submit.click();
      }
      if (event.key === 'Escape') cancel.click();
    });
    const actions = element('div', 'kind-actions');
    actions.append(submit, cancel);
    fieldset.append(
      field('Label', labelInput),
      field('Key', keyInput, 'namespace/name in lowercase letters, digits, - or _. Suggested from the label.'),
      field('When and how to use it', guidance),
      error, actions);
    wrap.append(open, fieldset);
    return wrap;
  }

  function build() {
    section = element('section', 'decision settings-group kinds-group');
    section.id = 'settings-kinds';
    const heading = element('h2', '', 'Item types');
    heading.id = 'kinds-heading';
    section.setAttribute('aria-labelledby', heading.id);
    notice = element('p', 'kind-notice subtle');
    notice.setAttribute('role', 'status');
    list = element('ul', 'kind-list');
    for (const setting of kinds) list.append(kindRow(setting));
    // Inputs sit inside the Settings form; Enter must not submit it.
    section.addEventListener('keydown', event => {
      if (event.key === 'Enter' && event.target.tagName === 'INPUT') event.preventDefault();
    });
    section.append(heading, element('p', 'subtle', intro), list, addForm(), notice);
    return section;
  }

  return {
    async load(token) {
      csrf = token;
      kinds = (await DecideAPI.request('/settings/kinds', { csrf })).kinds;
    },
    // section returns the Kinds section, built from the last loaded kinds.
    section() {
      return kinds.length ? build() : null;
    },
  };
})();
