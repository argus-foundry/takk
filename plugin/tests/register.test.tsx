import { expect, test } from 'claude-code/testing'
import { pollBoard } from '../hooks/connect'

const BAND = { plugin: 'takk', component: 'AbovePrompt', props: { hasSurvey: false, isCollapsed: false, isWorking: false, maxRows: 4, bodyColumns: 60, scroll: { offset: 0, bodyRows: 4 }, view: {} }, surface: 'terminal' } as const

test('the band shows open and answered counts', async ($, on) => {
  on('state.get', (_, e) => ({
    value: { value: e.key === 'status' ? { open: 4, answered: 2, isOffline: false } : null, version: 1 },
  }))
  const ui = await $.ui.mount(BAND)
  expect((await ui.find({ type: 'Text', text: /4 open/ }))?.text).toContain('takk board: 4 open')
  expect((await ui.find({ type: 'Text', text: /2 answered/ }))?.text).toContain('2 answered')
  expect(await ui.findAll({ type: 'Text', text: /^ • $/ })).toHaveLength(2)
  await ui.unmount()
})

test('the band says connecting, with no counts and no offline badge, before the first answer', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 0, answered: 0, isOffline: false, isConnecting: true }, version: 1 } }))
  const runs = openSession($, on, undefined)
  const ui = await $.ui.mount(BAND)
  expect((await ui.find({ type: 'Text', text: /connecting/ }))?.text).toBe('takk board: connecting…')
  expect(await ui.find({ type: 'Text', text: /offline/ })).toBeFalsy()
  expect(await ui.find({ type: 'Text', text: /open|answered/ })).toBeFalsy()
  expect(await ui.find({ type: 'Button', text: /^view takk board$/ })).toBeTruthy()
  expect(await ui.findAll({ type: 'Text', text: /^ • $/ })).toHaveLength(1)
  await ui.press({ key: 'view' })
  expect(runs.map(r => r.argv)).toEqual([['takk', 'open']])
  await ui.unmount()
})

test('the band says the project is not set up yet, not connecting or offline, and still offers the link', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 0, answered: 0, isOffline: false, isNew: true }, version: 1 } }))
  const ui = await $.ui.mount(BAND)
  expect((await ui.find({ type: 'Text', text: /not set up/ }))?.text).toBe('takk board: not set up for this project yet')
  expect(await ui.find({ type: 'Text', text: /connecting|offline|open|answered/ })).toBeFalsy()
  expect(await ui.find({ type: 'Button', text: /^view takk board$/ })).toBeTruthy()
  expect(await ui.findAll({ type: 'Text', text: /^ • $/ })).toHaveLength(1)
  await ui.unmount()
})

test('the band shows counts once the board answered, never connecting', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 2, answered: 1, isOffline: false, isConnecting: false }, version: 1 } }))
  const ui = await $.ui.mount(BAND)
  expect(await ui.find({ type: 'Text', text: /connecting/ })).toBeFalsy()
  expect((await ui.find({ type: 'Text', text: /2 open/ }))?.text).toContain('takk board: 2 open')
  await ui.unmount()
})

test('the band flags an unreachable board', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 1, answered: 0, isOffline: true }, version: 1 } }))
  const ui = await $.ui.mount(BAND)
  expect((await ui.find({ type: 'Text', text: /offline/ }))?.text).toBe('⚠ offline')
  expect(await ui.findAll({ type: 'Text', text: /^ • $/ })).toHaveLength(2)
  await ui.unmount()
})

test('the band stays out of the way with no status', async ($, on) => {
  on('state.get', () => ({ value: { value: null, version: 1 } }))
  on('ui.render', ($, e) => {
    const { Text } = $.ui.resolve(e)
    return <Text>engine</Text>
  })
  const ui = await $.ui.mount(BAND)
  expect(await ui.find({ type: 'Text', text: /takk board:/ })).toBeFalsy()
  await ui.unmount()
})

test('a survey suppresses the band even with pending answers', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 1, answered: 2, isOffline: false }, version: 1 } }))
  on('ui.render', ($, e) => {
    const { Text } = $.ui.resolve(e)
    return <Text>survey</Text>
  })
  const ui = await $.ui.mount({ ...BAND, props: { ...BAND.props, hasSurvey: true } })
  expect(await ui.find({ type: 'Text', text: /survey/ })).toBeTruthy()
  expect(await ui.find({ type: 'Text', text: /takk board:/ })).toBeFalsy()
  await ui.unmount()
})

const SET = { value: { open: 1, answered: 2, isOffline: true }, version: 1 }

for (const value of ['1', 'true', 'TRUE', ' Yes ']) {
  test(`TAKK_PLUGIN_DISABLED=${JSON.stringify(value)} empties the band, even offline`, async ($, on) => {
    on('state.get', () => ({ value: SET }))
    on('env.get', (_, e) => ({ value: e.name === 'TAKK_PLUGIN_DISABLED' ? value : undefined }))
    on('ui.render', ($, e) => {
      const { Text } = $.ui.resolve(e)
      return <Text>engine</Text>
    })
    const ui = await $.ui.mount(BAND)
    expect(await ui.find({ type: 'Text', text: /takk board:/ })).toBeFalsy()
    expect(await ui.find({ type: 'Text', text: /offline/ })).toBeFalsy()
    await ui.unmount()
  })
}

test('falsy values leave the band on', async ($, on) => {
  on('state.get', () => ({ value: SET }))
  on('env.get', (_, e) => ({ value: e.name === 'TAKK_PLUGIN_DISABLED' ? '0' : undefined }))
  const ui = await $.ui.mount(BAND)
  expect(await ui.find({ type: 'Text', text: /offline/ })).toBeTruthy()
  await ui.unmount()
})

function recordSession($: any, on: any, disabled: string | undefined) {
  const calls: string[] = []
  on('env.get', (_: unknown, e: { name: string }) => ({
    value: e.name === 'TAKK_PLUGIN_DISABLED' ? disabled : e.name === 'TAKK_TOKEN' ? 'secret' : e.name === 'TAKK_AUTOSTART' ? '1' : undefined,
  }))
  on('session.start', (_: unknown, e: { cwd: string }) => ({ cwd: e.cwd }))
  on('http.fetch', (_: unknown, e: { url: string }) => {
    calls.push(`fetch ${e.url}`)
    return { value: { ok: true, status: 204, text: '{}' } }
  })
  on('command.register', (_: unknown, e: { name: string }) => {
    calls.push('command.register')
    calls.push(`command ${e.name}`)
    return { value: undefined }
  })
  on('clock.every', () => {
    calls.push('clock.every')
    return { value: { cancel() {} } }
  })
  on('clock.after', () => {
    calls.push('clock.after')
    return { value: { cancel() {} } }
  })
  on('process.spawn', async function* () {
    calls.push('process.spawn')
    return { value: undefined }
  })
  return calls
}

test('a disabled session start does nothing: no HTTP, no command, no timer, no service', async ($, on) => {
  const calls = recordSession($, on, 'true')
  await $.session.start({ cwd: '/', surface: 'desktop', isInteractive: true })
  expect(calls).toEqual([])
})

test('an enabled session start registers the command and polls', async ($, on) => {
  const calls = recordSession($, on, undefined)
  await $.session.start({ cwd: '/', surface: 'desktop', isInteractive: true })
  expect(calls).toContain('command.register')
  expect(calls).toContain('command takk')
  expect(calls).not.toContain('command board')
  expect(calls).toContain('clock.every')
})

const RUN_OK = { exitCode: 0, stdout: 'Opened Decide in your browser.\n', stderr: '', isStdoutTruncated: false, isStderrTruncated: false }

function openSession($: any, on: any, cliPathFile: string | undefined, result = RUN_OK, disabled?: string) {
  const runs: { argv: readonly string[] }[] = []
  on('env.get', (_: unknown, e: { name: string }) => ({
    value: e.name === 'TAKK_DATA_DIR' ? '/data' : e.name === 'TAKK_PLUGIN_DISABLED' ? disabled : undefined,
  }))
  on('session.surfaces', () => ({ value: ['terminal'] }))
  on('fs.read', (_: unknown, e: { path: string }) => {
    if (e.path === '/data/cli-path' && cliPathFile !== undefined) return { value: cliPathFile }
    throw new Error('ENOENT')
  })
  on('process.run', (_: unknown, e: { argv: readonly string[] }) => {
    runs.push({ argv: e.argv })
    return { value: result }
  })
  return runs
}

test('/takk open runs the recorded CLI open path and reports no link', async ($, on) => {
  const runs = openSession($, on, '/opt/checkout/bin/takk\n')
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(runs.map(r => r.argv)).toEqual([['/opt/checkout/bin/takk', 'open']])
  expect(text).toBe('Opened Decide in your browser.')
  expect(text).not.toContain('ticket')
})

test('/takk open falls back to takk on PATH', async ($, on) => {
  const runs = openSession($, on, undefined)
  await $.command.run({ command: 'takk', args: 'open' })
  expect(runs.map(r => r.argv)).toEqual([['takk', 'open']])
})

test('/takk open never echoes the CLI output when the browser could not open', async ($, on) => {
  openSession($, on, undefined, { ...RUN_OK, stdout: 'Could not open a browser. Review link: http://x/decide#ticket=SECRET\n' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).not.toContain('SECRET')
  expect(text).toContain('takk open --print')
})

test('/takk open reports a CLI failure', async ($, on) => {
  openSession($, on, undefined, { ...RUN_OK, exitCode: 1, stdout: '', stderr: 'server did not become healthy\n' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toContain('server did not become healthy')
})

test('a disabled plugin does not run /takk open', async ($, on) => {
  const runs = openSession($, on, undefined, RUN_OK, '1')
  await $.command.run({ command: 'takk', args: 'open' })
  expect(runs).toEqual([])
})

test('the band offers a bracket-free view takk board link that runs the same open path as /takk', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 1, answered: 0, isOffline: false }, version: 1 } }))
  const runs = openSession($, on, '/opt/checkout/bin/takk')
  const ui = await $.ui.mount(BAND)
  expect(await ui.find({ type: 'Button', text: /^view takk board$/ })).toBeTruthy()
  expect(await ui.find({ type: 'Button', text: /[[\]]/ })).toBeFalsy()
  await ui.press({ key: 'view' })
  expect(runs.map(r => r.argv)).toEqual([['/opt/checkout/bin/takk', 'open']])
  await ui.unmount()
})

test('the band has no view takk board link while the board is offline', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 1, answered: 0, isOffline: true }, version: 1 } }))
  const ui = await $.ui.mount(BAND)
  expect(await ui.find({ type: 'Text', text: /offline/ })).toBeTruthy()
  expect(await ui.find({ type: 'Button', text: /view takk board/ })).toBeFalsy()
  await ui.unmount()
})

test('bare /takk opens Decide like /takk open', async ($, on) => {
  const runs = openSession($, on, undefined)
  const { text } = await $.command.run({ command: 'takk', args: '' })
  expect(runs.map(r => r.argv)).toEqual([['takk', 'open']])
  expect(text).toBe('Opened Decide in your browser.')
})

test('/takk status shows the board pane and does not open Decide', async ($, on) => {
  const runs = openSession($, on, undefined)
  await $.command.run({ command: 'takk', args: 'status' })
  expect(runs).toEqual([])
})

test('a disabled plugin leaves bare /takk saying so and runs nothing', async ($, on) => {
  const runs = openSession($, on, undefined, RUN_OK, 'true')
  const { text } = await $.command.run({ command: 'takk', args: '' })
  expect(text).toContain('disabled')
  expect(runs).toEqual([])
})

const LINK = 'http://localhost:7337/decide#ticket=SECRETTICKET'
// A successful open says nothing: the pane showing Decide is the confirmation.
const OPENED = ''

type Tab = { tabId: number | string; url: string; title: string }
type Opts = {
  surfaces?: string[]
  platform?: string
  /** How the pane's browser behaves for the tab Decide opens. */
  pane?: 'loads' | 'stuck' | 'blank' | 'missing' | 'noTabTools' | 'startError' | 'startThrows' | 'noTabId' | 'closeFails' | 'tabClosed' | 'stringIds' | 'lateTab' | 'neverListed' | 'renumbered' | 'tabUrlKey'
  existing?: Tab[]
  /** The sentence the browser ends its tab list with. */
  note?: string
  /** Extra top-level fields in the tab list's JSON. */
  jsonExtra?: Record<string, unknown>
  printed?: { exitCode: number; stdout: string; stderr?: string }
  printThrows?: boolean
}

/** A desktop session with a fake pane browser behind `$.mcp` and a CLI that prints LINK for --pane. */
function desktopSession($: any, on: any, opts: Opts = {}) {
  const pane = opts.pane ?? 'loads'
  const runs: string[][] = []
  const calls: { tool: string; args: Record<string, unknown> }[] = []
  const toasts: string[] = []
  const logs: string[] = [] // every ui.log line
  const transcript: string[] = [] // the ones that would land in the chat
  const connects: string[] = []
  const tabs: Tab[] = [...(opts.existing ?? [])]
  const ID = pane === 'stringIds' ? 'tab-7a' : pane === 'tabUrlKey' ? 'qzxv' : 7
  let pendingTab = 0
  let started = false
  let listings = 0
  const settled = () => ['loads', 'noTabId', 'stringIds', 'lateTab', 'renumbered', 'tabUrlKey'].includes(pane)
  const reply = (value: unknown, isError = false) => ({ value: { content: [{ type: 'text', text: typeof value === 'string' ? value : JSON.stringify(value) }], isError } })
  on('env.get', (_: unknown, e: { name: string }) => ({ value: e.name === 'TAKK_DATA_DIR' ? '/data' : undefined }))
  on('fs.read', () => {
    throw new Error('ENOENT')
  })
  on('clock.sleep', () => ({ value: undefined }))
  on('session.surfaces', () => ({ value: opts.surfaces ?? ['terminal', 'desktop'] }))
  on('session.info', () => ({ value: { platform: opts.platform ?? 'macos' } }))
  on('mcp.connect', (_: unknown, e: { server: string }) => {
    connects.push(e.server)
    return pane === 'missing'
      ? { value: { isConnected: false, reason: 'unlisted', message: 'not listed' } }
      : { value: { isConnected: true, server: e.server } }
  })
  on('mcp.call', (_: unknown, e: { tool: string; args: Record<string, unknown> }) => {
    calls.push({ tool: e.tool, args: e.args })
    switch (e.tool) {
      case 'tabs_context':
        if (pane === 'noTabTools') return reply(`no such tool, was ${LINK}`, true)
        // Once the page's script runs the ticket leaves the URL; `stuck` never does.
        if (settled()) for (const t of tabs) t.url = t.url.replace(/#ticket=\w+/, '')
        if (started && ++listings === 2 && pane === 'renumbered') for (const t of tabs) t.tabId = 8
        if (started && listings >= 2 && pane === 'tabClosed') tabs.length = 0
        if (pendingTab > 0 && --pendingTab === 0) tabs.push({ tabId: ID, url: LINK.replace(/#ticket=\w+/, ''), title: 'Decide' })
        // The shape Aaron's desktop app answers with: pretty-printed JSON in a text block,
        // letter-only tab ids, and the address under `tabUrl` rather than `url`.
        if (pane === 'tabUrlKey') return reply(JSON.stringify({ activeTabId: null, tabs: tabs.map(t => ({ tabId: t.tabId, tabUrl: t.url, label: t.title })) }, null, 2))
        if (opts.jsonExtra) return reply(JSON.stringify({ ...opts.jsonExtra, tabs: tabs.map(t => ({ ...t, url: t.url })) }))
        return reply(opts.note === undefined ? { tabs: tabs.map(t => ({ ...t, url: t.url })) } : `${JSON.stringify({ tabs: tabs.map(t => ({ ...t, url: t.url })) }, null, 2)}\n\n${opts.note}`)
      case 'preview_start':
        if (pane === 'startThrows') throw new Error(`cannot open ${LINK}`)
        if (pane === 'startError') return reply(`failed ${LINK}`, true)
        if (pane === 'neverListed') return reply({ ok: true, note: `opened ${LINK}` })
        if (pane === 'lateTab') {
          pendingTab = 2 // the tab shows up on the second listing after the start
          return reply('started')
        }
        started = true
        tabs.push({ tabId: ID, url: LINK, title: 'Decide' })
        return pane === 'noTabId' ? reply('started') : reply({ tabId: ID })
      case 'navigate': {
        const tab = tabs.find(t => t.tabId === e.args.tabId)
        if (tab) tab.url = String(e.args.url)
        return reply('ok')
      }
      case 'get_page_text':
        return reply(settled() ? 'Takk Decisions 2 open' : pane === 'blank' ? '' : 'TTakkLoading boards…')
      case 'read_network_requests':
        return reply(`GET ${LINK.replace(/#.*/, '').replace('/decide', '/decide/style.css')} 200\nGET ${LINK.replace('/decide', '/decide/app.js')} net::ERR_CERT_AUTHORITY_INVALID`)
      case 'read_console_messages':
        return reply(`Refused to load ${LINK} ticket=SECRETTICKET`)
      case 'tabs_close':
        if (pane === 'closeFails') return reply('cannot close', true)
        tabs.splice(0, tabs.length, ...tabs.filter(t => t.tabId !== e.args.tabId))
        return reply('closed')
      default:
        return reply('unknown', true)
    }
  })
  on('process.run', (_: unknown, e: { argv: readonly string[] }) => {
    runs.push([...e.argv])
    if (e.argv.includes('--pane') && opts.printThrows) throw new Error('could not read settings')
    if (e.argv.includes('--pane')) return { value: { ...RUN_OK, ...(opts.printed ?? { exitCode: 0, stdout: `${LINK}\n` }) } }
    return { value: RUN_OK }
  })
  on('ui.log', (_: unknown, e: { text: string; to?: string }) => {
    logs.push(e.text)
    if (e.to !== 'debug') transcript.push(e.text)
    return { value: undefined }
  })
  on('ui.toast', (_: unknown, e: { text: string }) => {
    toasts.push(e.text)
    return { value: undefined }
  })
  return { runs, calls, toasts, logs, transcript, connects, tabs, tools: () => calls.map(c => c.tool) }
}

const PRINT = ['takk', 'open', '--print', '--pane']
const EXTERNAL = ['takk', 'open']
const FELL_BACK = (why: string) => `Couldn't open the desktop pane (${why}); opened Decide in your browser.`

test('in the desktop app /takk opens a Decide tab, waits until it loaded, and never echoes the link', async ($, on) => {
  const s = desktopSession($, on)
  const { text } = await $.command.run({ command: 'takk', args: '' })
  expect(s.runs).toEqual([PRINT])
  expect(s.calls[1]).toEqual({ tool: 'preview_start', args: { url: LINK } })
  expect(s.tools()).toEqual(['tabs_context', 'preview_start', 'tabs_context', 'get_page_text'])
  expect(text).toBe(OPENED)
  expect(text).not.toContain('SECRET')
})

test('the band view takk board action uses the pane in the desktop app and toasts nothing', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 1, answered: 0, isOffline: false }, version: 1 } }))
  const s = desktopSession($, on)
  const ui = await $.ui.mount({ ...BAND, surface: 'desktop' })
  await ui.press({ key: 'view' })
  expect(s.tools()).toContain('preview_start')
  expect(s.toasts.join('\n')).not.toContain('SECRET')
  expect(s.toasts).toEqual([])
  await ui.unmount()
})

test('an open Decide tab is reused instead of piling up new tabs', async ($, on) => {
  const existing = [{ tabId: 3, url: 'http://localhost:7337/decide?board=1', title: 'Decide' }, { tabId: 4, url: 'https://example.com/', title: 'x' }]
  const s = desktopSession($, on, { existing })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(s.tools()).not.toContain('preview_start')
  expect(s.calls.find(c => c.tool === 'navigate')?.args).toEqual({ tabId: 3, url: LINK })
  expect(text).toBe(OPENED)
})

test('a tab that never loads is closed and the external browser opens, leaving no ticket in the pane', async ($, on) => {
  const s = desktopSession($, on, { pane: 'stuck' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(s.calls.find(c => c.tool === 'tabs_close')?.args).toEqual({ tabId: 7 })
  expect(s.tabs).toEqual([])
  expect(s.runs).toEqual([PRINT, EXTERNAL])
  expect(text).toBe(FELL_BACK("the page didn't load in 10 seconds"))
  expect(s.logs).toHaveLength(3)
  expect(s.logs[0]).toContain('pane page report')
  expect(s.logs[1]).toContain("pane diagnostics (the page didn't load)")
  expect(s.logs[2]).toBe("takk: desktop pane fell back to the browser: the page didn't load in 10 seconds")
  expect(`${text}${s.logs.join('')}`).not.toContain('SECRET')
})

test('a blank page counts as not rendered', async ($, on) => {
  const s = desktopSession($, on, { pane: 'blank' })
  s.tabs.length = 0
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(FELL_BACK("the page didn't load in 10 seconds"))
  expect(s.runs).toEqual([PRINT, EXTERNAL])
})

test('a tab that cannot be closed is blanked so the ticket does not stay in its address bar', async ($, on) => {
  const s = desktopSession($, on, { pane: 'closeFails' })
  s.tabs.length = 0
  await $.command.run({ command: 'takk', args: 'open' })
  const blanked = s.calls.filter(c => c.tool === 'navigate').at(-1)
  expect(blanked?.args).toEqual({ tabId: 7, url: 'about:blank' })
})

test('without the pane\'s tab tools nothing is opened and the external browser is used', async ($, on) => {
  const s = desktopSession($, on, { pane: 'noTabTools' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(s.tools()).toEqual(['tabs_context'])
  expect(s.runs).toEqual([PRINT, EXTERNAL])
  expect(text).toBe(FELL_BACK('the browser has no tab tools to check the page'))
  expect(`${text}${s.logs.join('')}`).not.toContain('SECRET')
})

test('a missing browser server falls back to the CLI open path', async ($, on) => {
  const s = desktopSession($, on, { pane: 'missing' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(s.runs).toEqual([PRINT, EXTERNAL])
  expect(s.calls).toEqual([])
  expect(text).toBe(FELL_BACK('the browser server is not available'))
})

for (const pane of ['startError', 'startThrows'] as const) {
  test(`a preview_start that ${pane === 'startError' ? 'returns an error' : 'throws'} falls back and leaks no link`, async ($, on) => {
    const s = desktopSession($, on, { pane })
    const { text } = await $.command.run({ command: 'takk', args: 'open' })
    expect(s.runs).toEqual([PRINT, EXTERNAL])
    expect(text).toBe(FELL_BACK(pane === 'startError' ? 'the browser would not open a tab' : 'an unexpected error'))
    expect(`${text}${s.logs.join('')}`).not.toContain('SECRET')
  })
}

test('a preview_start that names no tab is found through the tab list', async ($, on) => {
  const s = desktopSession($, on, { pane: 'noTabId' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(OPENED)
})

test('a CLI that prints no link falls back without calling the browser', async ($, on) => {
  const s = desktopSession($, on, { printed: { exitCode: 0, stdout: 'Could not open a browser. Review link: x\n' } })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(s.calls).toEqual([])
  expect(s.runs).toEqual([PRINT, EXTERNAL])
  expect(text).toBe(FELL_BACK('the CLI printed no link'))
})

test('a failed --print falls back and never echoes its output', async ($, on) => {
  const s = desktopSession($, on, { printed: { exitCode: 1, stdout: LINK } })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(s.calls).toEqual([])
  expect(text).toBe(FELL_BACK('the CLI could not provide a link'))
  expect(`${text}${s.logs.join('')}`).not.toContain('SECRET')
})

test('with the Settings option off, a desktop session opens the external browser and never touches the browser server', async ($, on) => {
  // `open --print --pane` refuses with a failure and no output while the option is off (the default).
  const s = desktopSession($, on, { printed: { exitCode: 1, stdout: '', stderr: 'the Claude desktop browser pane is turned off in Settings\n' } })
  const { text } = await $.command.run({ command: 'takk', args: '' })
  expect(s.runs).toEqual([PRINT, EXTERNAL])
  expect(s.connects).toEqual([])
  expect(s.calls).toEqual([])
  expect(text).toBe('Opened Decide in your browser.') // off is the default: nothing to explain
  expect(s.logs.filter(l => !l.includes('pane visibility'))).toEqual([])
})

test('a failed read of the Settings option means off', async ($, on) => {
  const s = desktopSession($, on, { printThrows: true })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(s.runs).toEqual([PRINT, EXTERNAL])
  expect(s.connects).toEqual([])
  expect(s.calls).toEqual([])
  expect(text).toBe(FELL_BACK('an unexpected error'))
})

test('a terminal session never touches the browser server', async ($, on) => {
  const s = desktopSession($, on, { surfaces: ['terminal'] })
  const { text } = await $.command.run({ command: 'takk', args: '' })
  expect(s.runs).toEqual([EXTERNAL])
  expect(s.connects).toEqual([])
  expect(s.calls).toEqual([])
  expect(text).toBe('Opened Decide in your browser.')
})

test('a fresh session starts in the connecting state, not offline', async ($, on) => {
  const written: { key: string; value: unknown }[] = []
  recordSession($, on, undefined)
  on('state.get', () => ({ value: { value: null, version: 0 } }))
  on('state.set', (_: unknown, e: { key: string; value: unknown }) => {
    written.push({ key: e.key, value: e.value })
    return { value: { isSet: true, version: written.length } }
  })
  await $.session.start({ cwd: '/', surface: 'desktop', isInteractive: true })
  const first = written.find(w => w.key === 'status')
  expect(first?.value).toEqual({ open: 0, answered: 0, isOffline: false, isConnecting: true })
})

test('tab ids that are not numbers still work', async ($, on) => {
  const s = desktopSession($, on, { pane: 'stringIds' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(OPENED)
  expect(s.calls.filter(c => c.tool === 'get_page_text').every(c => c.args.tabId === 'tab-7a')).toBe(true)
})

test('a new tab that is listed a moment late is still found', async ($, on) => {
  const s = desktopSession($, on, { pane: 'lateTab' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(OPENED)
  expect(s.logs.filter(l => !l.includes('pane visibility'))).toEqual([])
})

test('when the new tab is never found, a masked diagnostic is logged with no link, ticket or title', async ($, on) => {
  const s = desktopSession($, on, { pane: 'neverListed', existing: [{ tabId: 3, url: 'https://private.example/inbox?token=abc', title: 'My private inbox' }] })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(FELL_BACK('the new tab could not be found'))
  const diag = s.logs.find(l => l.includes('pane diagnostics'))
  expect(diag).toContain('preview_start=')
  expect(diag).toContain('tabs_context=')
  expect(diag).toContain('parsed 1 tabs, 1 known before')
  const everything = `${text}${s.logs.join('\n')}`
  for (const secret of ['SECRET', 'ticket', 'localhost:7337', 'private.example', 'inbox', 'token=abc']) expect(everything).not.toContain(secret)
})

test('a pane that renumbers the tab after the ticket redirect is still found and verified', async ($, on) => {
  const s = desktopSession($, on, { pane: 'renumbered' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(OPENED)
  expect(s.logs.filter(l => !l.includes('pane visibility'))).toEqual([])
  expect(s.runs).toEqual([PRINT])
})

test('a tab that is really gone falls back only after repeated misses, with masked diagnostics', async ($, on) => {
  const s = desktopSession($, on, { pane: 'tabClosed' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(FELL_BACK('the tab was closed'))
  expect(s.calls.filter(c => c.tool === 'tabs_context').length).toBeGreaterThanOrEqual(4)
  const diag = s.logs.find(l => l.includes('pane diagnostics (the tab was closed)'))
  expect(diag).toContain('looked for id 9')
  expect(diag).toContain('parsed 0 tabs')
  for (const secret of ['SECRET', 'ticket', 'localhost:7337']) expect(`${text}${s.logs.join('\n')}`).not.toContain(secret)
})

test('two presses of the same open run the pane open once and fall back once', async ($, on) => {
  const s = desktopSession($, on, { pane: 'stuck' })
  const [a, b] = await Promise.all([
    $.command.run({ command: 'takk', args: 'open' }),
    $.command.run({ command: 'takk', args: 'open' }),
  ])
  expect(s.runs.filter(r => r.includes('--pane')).length).toBe(1)
  expect(s.logs.filter(l => l.includes('fell back to the browser')).length).toBe(1)
  expect([a.text, b.text].filter(t => t.includes("Couldn't open")).length).toBe(1)
})

test('tabs whose address is under tabUrl and whose ids are letters are read from pretty-printed JSON text', async ($, on) => {
  const s = desktopSession($, on, { pane: 'tabUrlKey', existing: [{ tabId: 'abcd', url: 'https://private.example/x?token=abc', title: 'Other' }] })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(OPENED)
  expect(s.logs.filter(l => !l.includes('pane visibility'))).toEqual([])
  expect(s.calls.filter(c => c.tool === 'get_page_text').every(c => c.args.tabId === 'qzxv')).toBe(true)
})

test('an open Decide tab is reused when the browser names its address tabUrl', async ($, on) => {
  const s = desktopSession($, on, { pane: 'tabUrlKey', existing: [{ tabId: 'abcd', url: LINK.replace(/#ticket=\w+/, ''), title: 'Decide' }] })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(OPENED)
  expect(s.calls.some(c => c.tool === 'preview_start')).toBe(false)
  expect(s.calls.find(c => c.tool === 'navigate')?.args.tabId).toBe('abcd')
})

test('a hidden pane says how to show it, keeps the pane tab, does not open the external browser, and logs the wording', async ($, on) => {
  const s = desktopSession($, on, { pane: 'loads', note: `Browser pane: hidden. Page 'My private inbox' at ${LINK} ticket=SECRETTICKET` })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe('Decide is open in the Browser pane; press ⇧⌘B to show it.')
  expect(s.runs).toEqual([PRINT])
  expect(s.logs).toEqual(['takk: pane visibility: hidden; browser said: Browser pane: hidden. Page … at url …'])
  expect(`${text}${s.logs.join('')}`).not.toContain('SECRET')
})

test('browserOpen false in the tab list means the pane is not open, whatever the sentence says', async ($, on) => {
  const s = desktopSession($, on, { pane: 'loads', jsonExtra: { browserOpen: false } })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe('Decide is open in the Browser pane; press ⇧⌘B to show it.')
  expect(s.runs).toEqual([PRINT])
})

test('a pane that is not open is treated like a hidden one', async ($, on) => {
  const s = desktopSession($, on, { pane: 'loads', note: 'The Browser pane is not open.' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe('Decide is open in the Browser pane; press ⇧⌘B to show it.')
  expect(s.runs).toEqual([PRINT])
})

for (const [note, seen] of [['Browser pane: displayed.', 'displayed'], ['Something else entirely.', 'unknown']] as const) {
  test(`a ${seen} pane keeps the success message and logs the wording`, async ($, on) => {
    const s = desktopSession($, on, { pane: 'loads', note })
    const { text } = await $.command.run({ command: 'takk', args: 'open' })
    expect(text).toBe(OPENED)
    expect(s.runs).toEqual([PRINT])
    expect(s.logs[0]).toContain(`pane visibility: ${seen}; browser said: ${note}`)
  })
}

test('a stuck page logs which assets failed and what the console said, with no link or ticket', async ($, on) => {
  const s = desktopSession($, on, { pane: 'stuck' })
  await $.command.run({ command: 'takk', args: 'open' })
  const report = s.logs.find(l => l.includes('pane page report'))
  expect(report).toContain('/decide/style.css GET 200')
  expect(report).toContain('/decide/app.js GET net::ERR_CERT_AUTHORITY_INVALID')
  expect(report).toContain('Refused to load /decide')
  for (const secret of ['ticket', 'localhost:7337', 'SECRET', 'http:']) expect(report).not.toContain(secret)
})

test('a link at the domain (an older CLI) is refused before the pane is touched, with no link in the reply', async ($, on) => {
  const s = desktopSession($, on, { printed: { exitCode: 0, stdout: 'https://takk.board/decide?board=4#ticket=SECRETTICKET\n' } })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(FELL_BACK('the takk CLI is older than this plugin and gave a link the pane cannot load; update takk'))
  expect(s.calls).toEqual([])
  expect(s.connects).toEqual([])
  expect(s.logs[0]).toBe('takk: refused a pane link at host takk.board: the pane only loads local hosts (localhost, 127.0.0.1, *.localhost, *.test)')
  expect(s.logs).toHaveLength(2)
  expect(text).not.toContain('takk.board')
  expect(`${text}${s.logs.join('')}`).not.toContain('SECRET')
  expect(`${text}${s.logs.join('')}`).not.toContain('decide')
})

test('a *.localhost or *.test host is allowed for the pane', async ($, on) => {
  const s = desktopSession($, on, { printed: { exitCode: 0, stdout: 'http://takk.localhost:7337/decide#ticket=SECRETTICKET\n' } })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).not.toContain('older than this plugin')
  expect(s.connects.length).toBeGreaterThan(0)
})

test('on Windows the hidden-pane hint names Ctrl+Shift+B', async ($, on) => {
  desktopSession($, on, { pane: 'loads', note: 'Browser pane: hidden.', platform: 'windows' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe('Decide is open in the Browser pane; press Ctrl+Shift+B to show it.')
})

// Nothing a pane open diagnoses may reach the chat transcript: detail goes to the debug log, and the
// person sees at most one plain sentence, only when the pane is hidden or the open failed.
test('a successful pane open says nothing: no command text, no toast, no transcript line, detail only in the debug log', async ($, on) => {
  const s = desktopSession($, on, { pane: 'loads', note: 'The Browser pane is currently displayed.' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe('')
  expect(s.toasts).toEqual([])
  expect(s.transcript).toEqual([])
  expect(s.logs).toEqual(['takk: pane visibility: displayed; browser said: The Browser pane is currently displayed.'])
})

test('pressing view takk board on a displayed pane toasts nothing and logs nothing to the transcript', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 1, answered: 0, isOffline: false }, version: 1 } }))
  const s = desktopSession($, on, { pane: 'loads', note: 'The Browser pane is currently displayed.' })
  const ui = await $.ui.mount({ ...BAND, surface: 'desktop' })
  await ui.press({ key: 'view' })
  expect(s.tools()).toContain('get_page_text')
  expect(s.toasts).toEqual([])
  expect(s.transcript).toEqual([])
  await ui.unmount()
})

test('a hidden pane gives exactly the one show-the-pane sentence and nothing in the transcript', async ($, on) => {
  const s = desktopSession($, on, { pane: 'loads', note: 'Browser pane: hidden.' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe('Decide is open in the Browser pane; press ⇧⌘B to show it.')
  expect(s.transcript).toEqual([])
})

test('a failed open gives exactly the one fell-back sentence and keeps every diagnostic out of the transcript', async ($, on) => {
  const s = desktopSession($, on, { pane: 'stuck' })
  const { text } = await $.command.run({ command: 'takk', args: 'open' })
  expect(text).toBe(FELL_BACK("the page didn't load in 10 seconds"))
  expect(s.logs.length).toBeGreaterThan(0)
  expect(s.transcript).toEqual([])
})

test('/takk open finds the recorded CLI in ~/.takk/data, or the pre-1.2.2 folder until the CLI moves it', async ($, on) => {
  const legacy = '/home/u/Library/Application Support/takk'
  const files: Record<string, string> = {
    [`${legacy}/config.toml`]: 'port = 7337\n',
    [`${legacy}/cli-path`]: '/old/takk\n',
  }
  const runs: string[] = []
  on('env.get', (_: unknown, e: { name: string }) => ({ value: e.name === 'HOME' ? '/home/u' : undefined }))
  on('session.info', () => ({ value: { platform: 'macos' } }))
  on('session.surfaces', () => ({ value: ['terminal'] }))
  on('fs.read', (_: unknown, e: { path: string }) => {
    if (e.path in files) return { value: files[e.path] }
    throw new Error('ENOENT')
  })
  on('process.run', (_: unknown, e: { argv: readonly string[] }) => {
    runs.push(e.argv[0])
    return { value: RUN_OK }
  })
  await $.command.run({ command: 'takk', args: 'open' })
  files['/home/u/.takk/data/config.toml'] = 'port = 7337\n'
  files['/home/u/.takk/data/cli-path'] = '/home/u/.takk/bin/takk\n'
  await $.command.run({ command: 'takk', args: 'open' })
  delete files[`${legacy}/config.toml`]
  delete files['/home/u/.takk/data/config.toml']
  await $.command.run({ command: 'takk', args: 'open' })
  expect(runs).toEqual(['/old/takk', '/home/u/.takk/bin/takk', '/home/u/.takk/bin/takk'])
})

test('the band adds one line for a newer release, and none otherwise', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 1, answered: 0, isOffline: false, update: 'v1.5.0 is available · run ~/.takk/bin/takk update' }, version: 1 } }))
  const ui = await $.ui.mount(BAND)
  expect((await ui.find({ type: 'Text', text: /available/ }))?.text).toBe('takk v1.5.0 is available · run ~/.takk/bin/takk update')
  expect((await ui.find({ type: 'Text', text: /1 open/ }))?.text).toContain('takk board: 1 open')
  await ui.unmount()
})

/** A board that answers one poll; `release` is its /release body, or undefined for a server without one. */
function fakeEngine(release: object | undefined, failure?: string) {
  return {
    env: { get: async (name: string) => (name === 'TAKK_DATA_DIR' ? '/data' : undefined) },
    session: { info: async () => ({ platform: 'macos' }) },
    fs: {
      read: async (path: string) => {
        if (path === '/data/update-error' && failure !== undefined) return failure
        throw new Error('ENOENT')
      },
    },
    http: {
      fetch: async (url: string) => {
        if (url.endsWith('/release')) {
          return release ? { ok: true, status: 200, text: JSON.stringify(release) } : { ok: false, status: 404, text: '' }
        }
        const body = url.includes('/items') ? { counts: { open: 3, by_kind: { fyi: { open: 3 } } } } : { notices: [] }
        return { ok: true, status: 200, text: JSON.stringify(body) }
      },
    },
  } as never
}

const CONN = { base: 'http://127.0.0.1:7337', token: 'secret', boardId: 1, wake: true }
const FILE = 'v1.4.0 checksum did not match\n'

for (const [name, release, failure, update] of [
  ['a newer release', { current: 'v1.4.0', latest: 'v1.5.0', command: 'cli update' }, undefined, 'v1.5.0 is available · run cli update'],
  ['a failed update', { current: 'v1.4.0', latest: 'v1.5.0', error: 'no\nnetwork', command: 'cli update' }, undefined, 'update to v1.5.0 failed · run cli update · no network'],
  ['nothing newer, whatever a stale file says', { current: 'v1.4.0' }, FILE, undefined],
  ['a server too old to say, with a failed upgrade', undefined, FILE, 'update to v1.4.0 failed · run /takk:quickstart · checksum did not match'],
  ['a server too old to say, with no failure', undefined, undefined, undefined],
] as const) {
  test(`the poll reports ${name}`, async () => {
    const poll = await pollBoard(fakeEngine(release, failure), CONN)
    expect(poll.counts.open).toBe(3)
    expect(poll.update).toBe(update)
  })
}

/** A board holding these open counts, whose kinds endpoint marks `local/note` quiet. */
function countingEngine(open: Record<string, number>, fetched: string[]) {
  return {
    env: { get: async () => '/data' },
    session: { info: async () => ({ platform: 'macos' }) },
    fs: { read: async () => { throw new Error('ENOENT') } },
    http: {
      fetch: async (url: string) => {
        fetched.push(url)
        if (url.endsWith('/release')) return { ok: false, status: 404, text: '' }
        const body = url.endsWith('/kinds') ? { kinds: [{ key: 'local/check' }, { key: 'local/note', quiet: true }] }
          : url.includes('/items') ? { counts: { by_kind: Object.fromEntries(Object.entries(open).map(([kind, n]) => [kind, { open: n }])) } }
          : { notices: [] }
        return { ok: true, status: 200, text: JSON.stringify(body) }
      },
    },
  } as never
}

for (const [name, open, waiting, asks] of [
  ['leaves out todos', { decision: 7, fyi: 6, action: 15, todo: 3 }, 28, false],
  ['says nothing is open when only todos are left', { todo: 3 }, 0, false],
  ['counts a normal custom kind and not a quiet one', { decision: 2, todo: 3, 'local/check': 1, 'local/note': 4 }, 3, true],
  ['does not ask about kinds with nothing open', { fyi: 1, 'local/note': 0 }, 1, false],
] as const) {
  test(`the poll ${name}`, async () => {
    const fetched: string[] = []
    const poll = await pollBoard(countingEngine(open, fetched), CONN)
    expect(poll.counts.open).toBe(waiting)
    expect(fetched.some(url => url.endsWith('/boards/1/kinds'))).toBe(asks)
  })
}

/** A board whose action counts include actions waiting on a trigger. */
function waitingEngine(open: number, ready: number) {
  return {
    env: { get: async () => '/data' },
    session: { info: async () => ({ platform: 'macos' }) },
    fs: { read: async () => { throw new Error('ENOENT') } },
    http: {
      fetch: async (url: string) => {
        if (url.endsWith('/release')) return { ok: false, status: 404, text: '' }
        const body = url.includes('/items') ? { counts: { by_kind: { action: { open, ready } } } } : { notices: [] }
        return { ok: true, status: 200, text: JSON.stringify(body) }
      },
    },
  } as never
}

test('the poll leaves out actions waiting on a trigger and reports them', async () => {
  expect((await pollBoard(waitingEngine(5, 3), CONN)).counts).toEqual({ open: 3, waiting: 2 })
  expect((await pollBoard(waitingEngine(2, 0), CONN)).counts).toEqual({ open: 0, waiting: 2 })
  expect((await pollBoard(waitingEngine(2, 2), CONN)).counts).toEqual({ open: 2 })
})

test('the band does not say only that nothing is open while actions wait', async ($, on) => {
  on('state.get', (_, e) => ({
    value: { value: e.key === 'status' ? { open: 0, waiting: 2, answered: 0, isOffline: false } : null, version: 1 },
  }))
  const ui = await $.ui.mount(BAND)
  expect((await ui.find({ type: 'Text', text: /waiting/ }))?.text).toBe('takk board: 0 ready, 2 waiting')
  await ui.unmount()
})
