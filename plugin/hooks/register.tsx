// Board mod: a counts band, a command named after PRODUCT, an idle wake when a human answers,
// and a hint to consider the board on turns the person did not start.
//
// Every hook passes through to `next` and never throws: a stopped service, a
// missing credential or any bug here must not change how the session behaves.
// `$` only goes to top-level function declarations, which is what
// `claude plugin validate` follows. No hook awaits delivery: polling is a
// single-flight timer, and the wake is a fixed hint, never human text.
// The board hint only adds context; the rules are in hint.ts.
import { atom, read, update } from 'claude-code'
import type { Hook, Register } from 'claude-code'
import type { Status } from '../types'
import { decideHint, isAutomatedOrigin, readHistory, type Hint } from './hint'
import { PRODUCT, appendServerLog, cliPath, hintThresholds, transcriptTail, connect, disabled, healthy, paneSnapshot, pollBoard, setWakeClaim, type Connection, type PaneSnapshot } from './connect'
import { isDecideTab, isLoopbackLink, paneHost, mask, pageRendered, assetReport, paneVisibility, trailingNote, type PaneVisibility, shapeOf, tabIdOf, tabsOf, textOf, ticketConsumed, type TabRef } from './pane'
import { POLL_MS, STARTUP_RETRY_MS, Waker, type WakeEnv } from './wake'

type Engine = Parameters<Hook<'session.start'>>[0]

const status = atom({ plugin: 'takk', key: 'status' } as const, null)
const owner = atom({ plugin: 'takk', key: 'boot' } as const, '')

/** Everything one load keeps; a hot reload makes a fresh one. */
type Mod = {
  readonly boot: string
  humanPrompts: number
  pane: { view: 'Open' | 'Deferred' | 'History'; snapshot: PaneSnapshot } | undefined
  waker: Waker | undefined
  timer: { cancel(): void } | undefined
  startupTimer: { cancel(): void } | undefined
  isSpawning: boolean
  /** True while a click's open is running, so a second press of the same click cannot open twice. */
  isOpening: boolean
}

function newMod(): Mod {
  return {
    boot: Math.random().toString(36).slice(2, 10) + Math.random().toString(36).slice(2, 6),
    humanPrompts: 0,
    pane: undefined,
    waker: undefined,
    timer: undefined,
    startupTimer: undefined,
    isSpawning: false,
    isOpening: false,
  }
}

function envFor($: Engine, m: Mod): WakeEnv {
  let conn: Connection | undefined
  return {
    poll: async () => {
      conn = await connect($)
      return pollBoard($, conn)
    },
    isIdle: async () => {
      if (m.humanPrompts > 0 || (await $.session.info()).state?.status !== 'idle') return false
      if (!(await $.session.surfaces()).includes('terminal')) return false
      const box = await $.prompt.read()
      return box.text === '' && m.humanPrompts === 0 && (await $.session.info()).state?.status === 'idle'
    },
    submit: async text => {
      const result = await $.prompt.submit({ text })
      return result.drop === undefined
    },
    isCurrent: async () => (await read($, owner)) === m.boot,
    now: () => Date.now(),
    publish: async s => {
      await update($, status, () => s satisfies Status)
    },
    claim: async ids => conn !== undefined && await setWakeClaim($, conn, m.boot, ids, false),
    release: async ids => {
      if (conn) await setWakeClaim($, conn, m.boot, ids, true)
    },
    connected: async ({ afterMs, checks, lastFailure }) => {
      // Only a slow start is worth a line: it says where the time went, with no URL or credential.
      if (afterMs >= 5_000) $.ui.log(`${PRODUCT}: board connected after ${Math.round(afterMs / 1000)}s and ${checks} checks; last failure: ${lastFailure ?? 'none'}`)
    },
  }
}

/** An unreadable environment means enabled: the opt-out must be explicit. */
async function safeDisabled($: Engine): Promise<boolean> {
  try {
    return await disabled($)
  } catch {
    return false
  }
}

async function safe(work: () => Promise<unknown>): Promise<void> {
  try {
    await work()
  } catch {
    // fail open
  }
}

/** The hint for a turn the person did not start; any failure means none. */
async function boardHint($: Engine): Promise<Hint | undefined> {
  try {
    if (await disabled($)) return undefined
    const transcript = await transcriptTail($, text => readHistory(text).sawPerson)
    return decideHint({ transcript, now: await $.clock.now(), product: PRODUCT, ...(await hintThresholds($)) })
  } catch {
    return undefined
  }
}

/** One line per hint, for tuning the thresholds. It carries no message text. */
async function logHint($: Engine, hint: Hint, origin: string): Promise<void> {
  const line = `${new Date(await $.clock.now()).toISOString()} Board hint: trigger=${hint.trigger} session=${await $.session.id()} origin=${origin} turns=${hint.turns} away_minutes=${hint.awayMinutes}`
  await safe(async () => $.ui.log(`${PRODUCT}: ${line}`, { to: 'debug' }))
  await appendServerLog($, line)
}

/** "0 open" alone would read as all done while actions wait on a trigger. */
const openLabel = (s: { open: number; waiting?: number }) => (s.open === 0 && s.waiting ? `0 ready, ${s.waiting} waiting` : `${s.open} open`)

async function start($: Engine, m: Mod): Promise<void> {
  stop(m)
  await update($, owner, () => m.boot)
  // Nothing has answered yet: show "connecting", not offline, until the first check completes.
  await update($, status, () => ({ open: 0, answered: 0, isOffline: false, isConnecting: true }) satisfies Status)
  if ((await $.env.get('TAKK_AUTOSTART')) === '1') await safe(() => startService($, m))
  m.waker = new Waker(envFor($, m))
  const waker = m.waker
  m.timer = $.clock.every(POLL_MS, () => {
    void safe(() => waker.tick())
  })
  // Until the board first answers, check every second (the waker spaces its own
  // retries) so connecting ends within a second of the board being ready.
  m.startupTimer = $.clock.every(STARTUP_RETRY_MS, () => {
    if (waker.isAnswered || waker.isFenced) m.startupTimer?.cancel()
    else void safe(() => waker.tick())
  })
  $.clock.after(0, () => {
    void safe(() => waker.tick())
  })
}

function stop(m: Mod): void {
  m.waker?.fence()
  m.timer?.cancel()
  m.startupTimer?.cancel()
}

/** Starts the service for this session's life when nothing answers. */
async function startService($: Engine, m: Mod): Promise<string> {
  if (await healthy($)) return 'The board service is already running.'
  if (m.isSpawning) return 'The board service is starting.'
  m.isSpawning = true
  void (async () => {
    try {
      // The plugin-managed CLI is not on PATH, so run the recorded one.
      for await (const _ of $.process.spawn({ argv: [await cliPath($), 'serve'] })) {
        // Drain output; the child lives as long as this loop and the module.
      }
    } catch {
      // takk is not installed or exited; the status command will say so.
    } finally {
      m.isSpawning = false
    }
  })()
  return 'Starting the board service for this session.'
}

/** The desktop app's built-in browser server, by its tool-name and display spellings. */
const BROWSER_SERVERS = ['Claude_Browser', 'Claude Browser']

const FIND_TRIES = 4
const FIND_EVERY_MS = 500
const VERIFY_TRIES = 10
/** Consecutive tab listings without the tab before it counts as closed. */
const MISSES_BEFORE_CLOSED = 3
const VERIFY_EVERY_MS = 1000

/** What `open --print --pane` says when Settings leaves the pane off: not a failure, so nothing to explain. */
const PANE_OFF = /turned off in Settings/

/** Either the pane opened (`text`), or why it did not. A missing `reason` means the pane was not wanted (terminal session, setting off). Reasons never contain the link. */
type PaneResult = { opened: true } | { hidden: PaneVisibility } | { reason: string | undefined }


/** Calls one browser tool and keeps only what the opener reads; the raw result, which can repeat the link, goes no further. */
async function browserCall($: Engine, server: string, tool: string, args?: Record<string, unknown>) {
  const result = await $.mcp.call(server, tool, args)
  return { isError: result.isError, text: textOf(result), tabs: tabsOf(result), tabId: tabIdOf(result), shape: shapeOf(result), visibility: paneVisibility(result), note: trailingNote(result) }
}

/** Closes a pane tab that may hold an unconsumed ticket, or blanks it when it cannot be closed. */
async function wipeTab($: Engine, server: string, tab: TabRef): Promise<void> {
  try {
    const closed = await browserCall($, server, 'tabs_close', { tabId: tab.raw })
    if (!closed.isError) return
  } catch {
    // Fall through to blanking the tab.
  }
  try {
    await browserCall($, server, 'navigate', { tabId: tab.raw, url: 'about:blank' })
  } catch {
    // The ticket expires on its own within 90 seconds.
  }
}

type TabCheck = { state: 'loaded' | 'waiting' | 'missing'; tab: TabRef; visibility: PaneVisibility | undefined; note: string; shape: string; ids: string; count: number; pageShape: string }

/**
 * Looks at the pane tab once. The tab is found by the id we stored, else (the
 * pane may renumber it) as the one new Decide tab by address, else as the only
 * new tab; the id found then replaces the stored one. `missing` is one miss:
 * the caller needs several in a row before it believes the tab is gone.
 * `loaded` needs the ticket out of the URL and the page drawn.
 */
async function checkTab($: Engine, server: string, ref: TabRef, link: string, known: ReadonlySet<string>, pageShape: string): Promise<TabCheck> {
  const listed = await browserCall($, server, 'tabs_context')
  const fresh = listed.tabs.filter(t => !known.has(t.id))
  const tab = listed.tabs.find(t => t.id === ref.id) ?? (fresh.filter(t => isDecideTab(t.url, link)).length === 1 ? fresh.find(t => isDecideTab(t.url, link)) : undefined) ?? (fresh.length === 1 ? fresh[0] : undefined)
  const seen = { visibility: listed.visibility, note: listed.note, shape: listed.shape, ids: listed.tabs.map(t => mask(t.id)).join(','), count: listed.tabs.length }
  if (!tab) return { state: 'missing', tab: ref, pageShape, ...seen }
  if (!ticketConsumed(tab.url)) return { state: 'waiting', tab, pageShape, ...seen }
  const page = await browserCall($, server, 'get_page_text', { tabId: tab.raw })
  return { state: !page.isError && pageRendered(page.text) ? 'loaded' : 'waiting', tab, pageShape: page.shape, ...seen }
}

/** One masked line (key names, types and id formats only) saying what the opener saw when it gave up. */
async function logPaneDiagnostics($: Engine, why: string, ref: TabRef, check: TabCheck | undefined, known: ReadonlySet<string>): Promise<void> {
  const seen = check ? `tabs_context=${check.shape}; parsed ${check.count} tabs with ids [${check.ids}]; page=${check.pageShape}` : 'no check ran'
  await safe(async () => $.ui.log(`${PRODUCT}: pane diagnostics (${why}): looked for id ${mask(ref.id)}; ${known.size} tabs known before; ${seen}`, { to: 'debug' }))
}

/**
 * Opens Decide in the desktop app's browser pane, or answers undefined so the
 * caller falls back to the CLI's own open path. The pane is opt-in: the CLI's
 * `open --print --pane` prints a link only when the owner turned the setting on
 * in Decide's Settings, and exits without one otherwise. A failed read of the
 * setting therefore means off, and then the browser server is never touched.
 *
 * `preview_start` succeeding proves nothing, so the opener never claims
 * success on it. It needs the pane's tab tools to verify (without them it
 * falls back before opening anything), reuses an open Decide tab, and then
 * waits for the page's own script to consume the one-use ticket and draw. A tab
 * that does not get there is closed so no live ticket sits in the pane's
 * address bar, and the caller opens the external browser instead.
 *
 * The link lives only in this function's locals and goes only to the browser
 * server: it is never returned, toasted or logged, and nothing the server
 * answers is echoed, because a result can repeat the URL.
 */
async function openInPane($: Engine): Promise<PaneResult> {
  let opened: { server: string; tab: TabRef } | undefined
  try {
    if (!(await $.session.surfaces()).includes('desktop')) return { reason: undefined }
    const run = await $.process.run([await cliPath($), 'open', '--print', '--pane'], { timeoutMs: 30_000 })
    const url = run.stdout.trim()
    if (run.exitCode !== 0) return { reason: PANE_OFF.test(run.stderr) ? undefined : 'the CLI could not provide a link' }
    if (!/^https?:\/\/\S+$/.test(url)) return { reason: 'the CLI printed no link' }
    // The pane blocks the subresources of any non-loopback page (the domain), so a link anywhere
    // else means an older CLI that does not know the pane: refuse it before opening anything.
    if (!isLoopbackLink(url)) {
      // A hostname is not a secret; the ticket and path stay out of the log.
      await safe(async () => $.ui.log(`${PRODUCT}: refused a pane link at host ${paneHost(url)?.host ?? '(unreadable)'}: the pane only loads local hosts (localhost, 127.0.0.1, *.localhost, *.test)`, { to: 'debug' }))
      return { reason: 'the takk CLI is older than this plugin and gave a link the pane cannot load; update takk' }
    }
    let server: string | undefined
    for (const name of BROWSER_SERVERS) {
      const connection = await $.mcp.connect(name)
      if (connection.isConnected) {
        server = connection.server
        break
      }
    }
    if (server === undefined) return { reason: 'the browser server is not available' }
    const before = await browserCall($, server, 'tabs_context')
    if (before.isError) return { reason: 'the browser has no tab tools to check the page' }
    const existing = before.tabs.find(t => isDecideTab(t.url, url))
    let tab: TabRef | undefined
    if (existing) {
      const moved = await browserCall($, server, 'navigate', { tabId: existing.raw, url })
      if (!moved.isError) tab = existing
    } else {
      const started = await browserCall($, server, 'preview_start', { url })
      if (started.isError) return { reason: 'the browser would not open a tab' }
      const known = new Set(before.tabs.map(t => t.id))
      tab = started.tabId
      let listed = before
      for (let i = 0; tab === undefined && i < FIND_TRIES; i++) {
        if (i > 0) await $.clock.sleep(FIND_EVERY_MS)
        listed = await browserCall($, server, 'tabs_context')
        tab = listed.tabs.find(t => !known.has(t.id)) ?? listed.tabs.find(t => isDecideTab(t.url, url) && !known.has(t.id))
      }
      if (tab === undefined) {
        // Masked structure only: no URL, ticket, title or tab content.
        await safe(async () => $.ui.log(`${PRODUCT}: pane diagnostics: preview_start=${started.shape}; tabs_context=${listed.shape}; parsed ${listed.tabs.length} tabs, ${known.size} known before`, { to: 'debug' }))
      }
    }
    if (tab === undefined) return { reason: 'the new tab could not be found' }
    opened = { server, tab }
    const known = new Set(before.tabs.map(t => t.id))
    let current: TabRef = tab
    let check: TabCheck | undefined
    let misses = 0
    for (let i = 0; i < VERIFY_TRIES; i++) {
      check = await checkTab($, server, current, url, known, check?.pageShape ?? '')
      if (check.state === 'loaded') {
        // The tab is real, but the pane lives in a side panel the user controls: a tool cannot
        // bring it on screen. Log the sentence the browser ended its tab list with (no link), so
        // its wording can be matched, and do not claim success while it says the pane is not shown.
        await safe(async () => $.ui.log(`${PRODUCT}: pane visibility: ${check!.visibility ?? 'unknown'}; browser said: ${check!.note || '(nothing after the tab list)'}`, { to: 'debug' }))
        if (check.visibility === 'hidden' || check.visibility === 'not-open') return { hidden: check.visibility }
        return { opened: true }
      }
      if (check.state === 'missing') {
        // One missing listing is not a closed tab: the list can lag or the tab be renumbered.
        misses += 1
        if (misses >= MISSES_BEFORE_CLOSED) {
          await logPaneDiagnostics($, 'the tab was closed', current, check, known)
          return { reason: 'the tab was closed' }
        }
      } else {
        misses = 0
        current = check.tab
        opened = { server, tab: current }
      }
      await $.clock.sleep(VERIFY_EVERY_MS)
    }
    // Before closing the stuck tab, ask the browser what the page's requests and console said.
    await safe(async () => {
      const net = await browserCall($, server, 'read_network_requests', { tabId: current.raw })
      const con = await browserCall($, server, 'read_console_messages', { tabId: current.raw })
      $.ui.log(`${PRODUCT}: pane page report: ${assetReport({ content: [{ type: 'text', text: net.text }] }, { content: [{ type: 'text', text: con.text }] })}`, { to: 'debug' })
    })
    await wipeTab($, server, current)
    await logPaneDiagnostics($, "the page didn't load", current, check, known)
    return { reason: "the page didn't load in 10 seconds" }
  } catch {
    if (opened) await safe(() => wipeTab($, opened!.server, opened!.tab))
    return { reason: 'an unexpected error' }
  }
}

/**
 * Opens Decide: in the desktop browser pane when it can, else through the
 * CLI's own open path. Either way the mod reports only the outcome, never the
 * one-use review link.
 */
async function openDecide($: Engine, m: Mod): Promise<string | undefined> {
  // The pane check takes seconds, so a second press of the same click must not start another open.
  if (m.isOpening) return undefined
  m.isOpening = true
  try {
    const pane = await openInPane($)
    if ('opened' in pane) return undefined // success is silent: the pane showing Decide is the confirmation
    if ('hidden' in pane) {
      // Decide is open in the pane but the person cannot see it yet. No tool can show the pane,
      // so say how; the external browser stays for real failures only.
      const { platform } = await $.session.info()
      return `Decide is open in the Browser pane; press ${platform === 'macos' ? '⇧⌘B' : 'Ctrl+Shift+B'} to show it.`
    }
    const outcome = await openExternal($)
    if (pane.reason === undefined) return outcome
    const why = pane.reason
    await safe(async () => $.ui.log(`${PRODUCT}: desktop pane fell back to the browser: ${why}`, { to: 'debug' }))
    return `Couldn't open the desktop pane (${why}); ${outcome.charAt(0).toLowerCase()}${outcome.slice(1)}`
  } finally {
    m.isOpening = false
  }
}

async function openExternal($: Engine): Promise<string> {
  try {
    const run = await $.process.run([await cliPath($), 'open'], { timeoutMs: 30_000 })
    if (run.exitCode !== 0) return `Could not open Decide: ${run.stderr.trim().split('\n')[0] || 'the CLI failed'}`
    return run.stdout.startsWith('Opened') ? 'Opened Decide in your browser.' : 'Could not open a browser. Run `takk open --print` in your terminal.'
  } catch {
    return 'Could not run the takk CLI. Run the quickstart skill, then try again.'
  }
}

async function boardCommand($: Engine, m: Mod, args: string): Promise<string> {
  const word = args.trim().split(/\s+/)[0] ?? ''
  if (word === 'start') return startService($, m)
  if (word === '' || word === 'open') return (await openDecide($, m)) ?? ''
  const view = word === 'deferred' ? 'Deferred' : word === 'history' ? 'History' : 'Open'
  try {
    m.pane = { view, snapshot: await paneSnapshot($) }
    const result = await $.ui.open({ id: 'board', title: 'Board', rows: 9, closeOnEscape: true })
    $.ui.invalidate('ui.render')
    return result.isPlaced ? '' : 'The board pane is unavailable on this surface.'
  } catch {
    return 'Could not load the board. Check the service and your credential.'
  }
}

function itemView(item: PaneSnapshot['items'][number]): 'Open' | 'Deferred' | 'History' {
  return item.terminal ? 'History' : item.deferred_at ? 'Deferred' : 'Open'
}

function displayText(text: string): string {
  return text.replace(/[\x00-\x1f\x7f-\x9f]/g, ' ')
}

export const register: Register = on => {
  const m = newMod()

  on('session.start', async ($, e, next) => {
    if (await safeDisabled($)) return next(e)
    await safe(() => $.command.register({ name: PRODUCT, description: 'Open Decide in the browser, or show status, deferred or history items, or start the board service' }))
    await safe(() => start($, m))
    return next(e)
  })

  on('session.end', ($, e, next) => {
    stop(m)
    return next(e)
  })

  on('session.state', ($, e, next) => {
    if (e.status === 'idle') {
      const waker = m.waker
      if (waker) $.clock.after(0, () => void safe(() => waker.tick()))
    }
    return next(e)
  })

  on('prompt.submit', async ($, e, next) => {
    if (!next.origin.isByPerson) {
      // A delivery into a running turn (`turnId`) does not start one.
      const hint = e.turnId === undefined && isAutomatedOrigin(e.origin.kind) ? await boardHint($) : undefined
      if (!hint) return next(e)
      const result = await next({ ...e, context: [...(e.context ?? []), hint.text] })
      if (result.drop === undefined) await safe(() => logHint($, hint, e.origin.kind))
      return result
    }
    m.humanPrompts += 1
    try {
      return await next(e)
    } finally {
      m.humanPrompts -= 1
    }
  }).catch(($, e, next) => next(e))

  on('command.run', { command: PRODUCT }, async ($, e) => ({
    text: (await safeDisabled($)) ? `The ${PRODUCT} board plugin is disabled in this environment.` : await boardCommand($, m, e.args),
  }))

  on('ui.render', { component: 'Pane', requestId: 'board' }, async ($, e, next) => {
    const pane = m.pane
    const counts = await read($, status)
    if (!pane) return next(e)
    const { Box, Text } = $.ui.resolve(e)
    const entries = pane.snapshot.items.filter(item => itemView(item) === pane.view)
    const labels = new Map(pane.snapshot.definitions?.map(kind => [`${kind.key}/${kind.version}`, kind.label]))
    return (
      <Box flexDirection="column">
        <Text bold>{pane.view}</Text>
        {counts ? <Text dimColor>{openLabel(counts)}, {counts.answered} answered{counts.isOffline ? ' (board unreachable, showing the last counts)' : ''}</Text> : null}
        <Text>Decide at {pane.snapshot.boardUrl}</Text>
        <Text dimColor>Open Decide in your browser · /{PRODUCT} open</Text>
        {entries.map(item => (
          <Text key={String(item.id)} wrap="truncate-end">#{item.id} {displayText(labels.get(`${item.kind}/${item.kind_version}`) ?? item.kind)} · {displayText(item.subject)}</Text>
        ))}
        {entries.length === 0 ? <Text dimColor>No items in this view.</Text> : null}
        {pane.snapshot.next_id ? <Text dimColor>Showing the first 100 board items. Use Decide for the full list.</Text> : null}
      </Box>
    )
  })

  on('ui.render', { component: 'AbovePrompt' }, async ($, e, next) => {
    const s = await read($, status)
    if (e.props.hasSurvey || !s || (await safeDisabled($))) return next(e)
    const { Box, Button, Text } = $.ui.resolve(e)
    const band = (
      <Box>
        {s.isNew ? (
          <Text dimColor>{PRODUCT} board: not set up for this project yet</Text>
        ) : s.isConnecting ? (
          <Text dimColor>{PRODUCT} board: connecting…</Text>
        ) : (
          <Text dimColor>{PRODUCT} board: {openLabel(s)}</Text>
        )}
        {s.isConnecting || s.isNew ? null : <Text dimColor> • </Text>}
        {s.isConnecting || s.isNew ? null : (
          <Text color={s.answered > 0 ? 'warning' : undefined} bold={s.answered > 0}>
            {s.answered} answered
          </Text>
        )}
        <Text dimColor> • </Text>
        {s.isOffline ? <Text color="warning">⚠ offline</Text> : <Button key="view" plain onPress={() => void safe(async () => {
          const text = await openDecide($, m)
          if (text) $.ui.toast(text)
        })}><Text color="suggestion" underline>view takk board</Text></Button>}
      </Box>
    )
    if (!s.update) return band
    return (
      <Box flexDirection="column">
        {band}
        <Text dimColor wrap="truncate-end">{PRODUCT} {s.update}</Text>
      </Box>
    )
  })
}
