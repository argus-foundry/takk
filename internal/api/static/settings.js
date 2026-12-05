'use strict';

const form = document.querySelector('#settings-form');
const fields = document.querySelector('#settings-fields');
const status = document.querySelector('#settings-status');
const submit = form.querySelector('[type=submit]');
const discard = form.querySelector('[type=reset]');
const restart = document.querySelector('#restart-status');
const domain = document.querySelector('#domain-status');
const domainReady = document.querySelector('#domain-ready');
const openDomain = document.querySelector('#domain-handoff');
let view;
let csrf;
let saving = false;
let inputs;
let domainPoll;
let kindsSection;

const boardID = new URLSearchParams(location.search).get('board');
if (/^[1-9]\d*$/.test(boardID)) document.querySelector('#settings-back').href = '/decide?board=' + boardID;

async function linkDomainSetup() {
  if (!view.domain_pending) return;
  try {
    const boards = await DecideAPI.request('/boards?limit=100', { csrf });
    const setup = boards.boards.find(board => board.mode === 'onboarding');
    if (setup) document.querySelector('#domain-board').href = '/decide?board=' + setup.id;
  } catch {
    // Decide still provides the board picker and session recovery.
  }
}

function showDomainStatus() {
  clearTimeout(domainPoll);
  domain.hidden = !view.domain_pending;
  domainReady.hidden = !view.domain_origin || location.origin === view.domain_origin;
  if (view.domain_pending) domainPoll = setTimeout(refreshDomain, 1500);
}

async function refreshDomain() {
  const displayed = view;
  try {
    const current = await DecideAPI.request('/settings', { csrf, signal: AbortSignal.timeout(5000) });
    if (view === displayed && !saving) {
      view.domain_pending = current.domain_pending;
      view.domain_origin = current.domain_origin;
    }
  } catch {
    // A subsequent check can resume polling after a transient failure.
  }
  showDomainStatus();
}

openDomain.addEventListener('click', async () => {
  openDomain.disabled = true;
  try {
    const { url } = await DecideAPI.request('/human-sessions/domain-handoff', { method: 'POST', csrf });
    const target = new URL(url);
    if (target.origin !== view.domain_origin || target.pathname !== '/decide') throw Error('Unexpected review address.');
    if (/^[1-9]\d*$/.test(boardID)) target.searchParams.set('board', boardID);
    location.assign(target.href);
  } catch {
    status.textContent = 'Could not open the new address. Check the board domain and try again.';
    openDomain.disabled = false;
  }
});

function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text) node.textContent = text;
  return node;
}

function control(setting) {
  const input = element(setting.type === 'choice' ? 'select' : 'input', 'settings-input');
  input.id = setting.key;
  if (setting.type === 'choice') {
    for (const option of setting.options) {
      const item = element('option', '', option.label);
      item.value = option.value;
      input.append(item);
    }
  } else {
    input.type = { boolean: 'checkbox', integer: 'number' }[setting.type] || 'text';
    input.autocomplete = 'off';
  }
  input.disabled = !!setting.unavailable;
  input.setAttribute('aria-describedby', setting.key + '-description');
  if (setting.type === 'boolean') input.checked = setting.value;
  else input.value = setting.type === 'list' ? setting.value.join(', ') : setting.value;
  return input;
}

function themePicker(setting) {
  const picker = element('fieldset', 'theme-picker');
  picker.id = setting.key;
  picker.disabled = !!setting.unavailable;
  picker.setAttribute('aria-describedby', 'theme-description');
  picker.append(element('legend', '', setting.label));
  const description = element('p', 'subtle', setting.description);
  description.id = 'theme-description';
  picker.append(description);

  const choices = element('div', 'theme-choices');
  const custom = new Map((view.custom_themes || []).map(entry => [entry.id, entry]));
  const remove = element('button', 'btn ghost', 'Delete custom theme');
  remove.type = 'button';
  const warning = element('p', 'hint');
  warning.hidden = true;
  warning.setAttribute('role', 'status');
  function previewTheme(id) {
    const entry = custom.get(id);
    applyBoardTheme(entry?.extends || id, entry?.id);
    remove.hidden = !entry;
    const issues = entry?.warnings || [];
    warning.textContent = issues.length ? 'Below AA contrast: ' + issues.map(issue => issue.label.toLowerCase()).join(', ') + '.' : '';
    warning.hidden = !warning.textContent;
  }
  const selected = () => picker.querySelector(':checked').value;
  remove.addEventListener('click', async () => {
    const entry = custom.get(selected());
    if (!entry || !window.confirm(`Delete ${entry.name}?`)) return;
    remove.disabled = true;
    try {
      await DecideAPI.request('/settings/themes/' + entry.id, { method: 'DELETE', csrf });
      await refreshThemeChoices();
      status.textContent = 'Custom theme deleted.';
    } catch (error) {
      status.textContent = error.message;
    } finally {
      remove.disabled = false;
    }
  });
  for (const option of setting.options) {
    const label = element('label', 'theme-choice');
    const radio = element('input');
    radio.type = 'radio';
    radio.name = setting.key;
    radio.value = option.value;
    radio.checked = option.value === setting.value;
    radio.addEventListener('input', () => previewTheme(radio.value));

    const art = element('span', 'theme-art');
    art.setAttribute('aria-hidden', 'true');
    const customTheme = custom.get(option.value);
    const palettes = option.value === 'system' ? ['sparse', 'prism'] : [customTheme?.extends || option.value];
    for (const palette of palettes) {
      const sample = element('span', 'theme-sample', 'Aa');
      sample.dataset.preview = palette;
      if (customTheme) sample.dataset.customTheme = customTheme.id;
      art.append(sample);
    }
    label.append(radio, art, element('span', 'theme-name', option.label));
    choices.append(label);
  }
  const actions = element('div', 'theme-actions');
  actions.append(remove);
  picker.append(choices, actions, warning, themePrompt());
  const invalid = [...custom.values()].filter(entry => entry.error);
  if (invalid.length) {
    const errors = element('ul', 'theme-errors hint');
    for (const entry of invalid) errors.append(element('li', '', `${entry.name}: ${entry.error}`));
    picker.append(errors);
  }
  previewTheme(setting.value);
  return picker;
}

function themePrompt() {
  const details = element('details', 'theme-prompt');
  const prompt = element('textarea', 'settings-input');
  prompt.readOnly = true;
  prompt.value = 'Using the theme-authoring skill, make me a board theme that looks like ___';
  prompt.setAttribute('aria-label', 'Theme prompt');
  const copy = element('button', 'btn', 'Copy theme prompt');
  copy.type = 'button';
  copy.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(prompt.value);
      copy.textContent = 'Copied';
    } catch {
      prompt.focus();
      prompt.select();
    }
  });
  details.append(element('summary', '', 'Make your own with your agent'), prompt, copy);
  return details;
}

async function refreshThemeChoices() {
  const current = await DecideAPI.request('/settings', { csrf });
  const index = view.fields.findIndex(field => field.key === 'theme');
  const setting = current.fields.find(field => field.key === 'theme');
  view.fields[index] = setting;
  view.custom_themes = current.custom_themes;
  const old = inputs.get('theme');
  const value = old.querySelector(':checked').value;
  const next = themePicker({ ...setting, value: setting.options.some(option => option.value === value) ? value : setting.value });
  old.replaceWith(next);
  inputs.set('theme', next);
  setActions();
}


function render() {
  fields.replaceChildren();
  inputs = new Map();
  const groups = new Map();
  for (const setting of view.fields) {
    if (!groups.has(setting.group)) {
      const group = element('section', 'decision settings-group');
      group.append(element('h2', '', setting.group));
      groups.set(setting.group, group);
      fields.append(group);
    }
    if (setting.key === 'kinds' && kindsSection) continue;
    if (setting.key === 'theme') {
      const picker = themePicker(setting);
      groups.get(setting.group).append(picker);
      inputs.set(setting.key, picker);
      continue;
    }
    const row = element('div', 'settings-row');
    const copy = element('div', 'settings-copy');
    const label = element('label', '', setting.label);
    label.htmlFor = setting.key;
    const description = element('p', 'subtle', setting.description);
    description.id = setting.key + '-description';
    copy.append(label, description);
    if (setting.unavailable) copy.append(element('p', 'hint', setting.unavailable));
    else if (setting.requires_restart) copy.append(element('p', 'settings-effect', 'Requires restart'));
    const input = control(setting);
    inputs.set(setting.key, input);
    row.append(copy, input);
    groups.get(setting.group).append(row);
  }
  // The same Kinds node is reinserted so unsaved guidance survives a render.
  if (kindsSection) {
    const defaults = groups.get('Board defaults');
    if (defaults) defaults.after(kindsSection);
    else fields.append(kindsSection);
  }
  showDomainStatus();
  restart.hidden = !view.restart_command && !view.restart_message;
  document.querySelector('#restart-message').textContent = view.restart_message || '';
  const command = document.querySelector('#restart-command');
  command.textContent = view.restart_command || '';
  command.hidden = !view.restart_command;
  form.hidden = false;
  setActions();
}

function changes() {
  const updates = {};
  for (const setting of view.fields) {
    const input = inputs.get(setting.key);
    if (!input || input.disabled) continue;
    let value = input.value;
    if (setting.key === 'theme') value = input.querySelector(':checked').value;
    if (setting.type === 'boolean') value = input.checked;
    if (setting.type === 'integer') value = input.valueAsNumber;
    if (setting.type === 'list') value = input.value.split(',').map(kind => kind.trim()).filter(Boolean);
    if (JSON.stringify(value) !== JSON.stringify(setting.value)) updates[setting.key] = value;
  }
  return updates;
}

function setActions() {
  const changed = Object.keys(changes()).length > 0;
  submit.disabled = saving || !changed;
  discard.disabled = saving || !changed;
  form.dataset.dirty = saving || changed;
}

form.addEventListener('input', () => {
  status.textContent = '';
  setActions();
});
form.addEventListener('reset', event => {
  event.preventDefault();
  render();
  status.textContent = '';
});
form.addEventListener('submit', async event => {
  event.preventDefault();
  if (saving) return;
  const data = changes();
  saving = true;
  setActions();
  for (const input of inputs.values()) input.disabled = true;
  try {
    view = await DecideAPI.request('/settings', { method: 'PATCH', csrf, data });
    render();
    await linkDomainSetup();
    status.textContent = view.service_error || (view.service_transition ? 'Login service change started. Reload after the board reconnects.' : 'Settings saved.');
  } catch (error) {
    status.textContent = error.message;
    for (const setting of view.fields) {
      const input = inputs.get(setting.key);
      if (input) input.disabled = !!setting.unavailable;
    }
  } finally {
    saving = false;
    setActions();
  }
});

async function load() {
  try {
    const session = await DecideAPI.request('/human-sessions/current');
    csrf = session.csrf;
    view = await DecideAPI.request('/settings', { csrf });
    try {
      await SettingsKinds.load(csrf);
      kindsSection = SettingsKinds.section();
    } catch {
      // Without the kinds endpoints the comma-separated field remains.
    }
    render();
    await linkDomainSetup();
    status.textContent = view.service_error || '';
  } catch (error) {
    status.textContent = error.status === 401 || error.status === 403
      ? 'Open Decide using your local owner session to manage settings.' : error.message;
  }
}

load();
