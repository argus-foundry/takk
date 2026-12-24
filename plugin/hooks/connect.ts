// The only file that names the product: environment variables and the data
// directory layout. Keep it in step with internal/brand and cmd/takk/init.go
// (see the rename checklist in docs/plugin.md). Each `$` helper is a top-level
// function declaration, which is what `claude plugin validate` follows.
import type { Hook } from 'claude-code'
import { NO_CREDENTIAL, projectName, type Poll } from './wake'

type Engine = Parameters<Hook<'session.start'>>[0]

export const HTTP_TIMEOUT_MS = 2_000

/** The product label shown in the band. */
export const PRODUCT = 'takk'

/**
 * True when `TAKK_PLUGIN_DISABLED` is "1", "true" or "yes" (any case) in the
 * session's environment. A host that runs sessions with its own board
 * integration sets it so this plugin does nothing there.
 */
export async function disabled($: Engine): Promise<boolean> {
  const value = (await $.env.get('TAKK_PLUGIN_DISABLED')) ?? ''
  return ['1', 'true', 'yes'].includes(value.trim().toLowerCase())
}

export type Connection = { base: string; token: string; boardId: number; wake: boolean }

export type PaneItem = {
  id: number
  kind: string
  kind_version: number
  subject: string
  terminal: boolean
  deferred_at?: string
}

export type PaneSnapshot = {
  boardUrl: string
  items: PaneItem[]
  definitions?: { key: string; version: number; label: string }[]
  next_id?: number
}

async function readText($: Engine, path: string): Promise<string | undefined> {
  try {
    const text = (await $.fs.read(path)).trim()
    return text === '' ? undefined : text
  } catch {
    return undefined
  }
}

/**
 * Mirrors config.DataDir: `~/.takk/data`, or the pre-1.2.2 folder in the
 * user configuration directory until the CLI's first run moves it.
 */
async function dataDir($: Engine): Promise<string | undefined> {
  const dir = await $.env.get('TAKK_DATA_DIR')
  if (dir) return dir
  const home = await $.env.get('HOME')
  if (!home) return undefined
  const current = `${home}/.takk/data`
  const { platform } = await $.session.info()
  const root = platform === 'macos'
    ? `${home}/Library/Application Support`
    : (await $.env.get('XDG_CONFIG_HOME')) || `${home}/.config`
  const legacy = `${root}/takk`
  // The mod can only read files: config.toml marks a folder in use.
  if (await readText($, `${current}/config.toml`) !== undefined) return current
  return await readText($, `${legacy}/config.toml`) !== undefined ? legacy : current
}

async function configText($: Engine): Promise<string> {
  const directory = await dataDir($)
  const file = (await $.env.get('TAKK_CONFIG')) || (directory && `${directory}/config.toml`)
  return file ? (await readText($, file)) || '' : ''
}

function tableOf(config: string, name: string): string {
  return config.split(/^\s*\[(?!\[)/m).find(section => section.startsWith(`${name}]`)) || ''
}

async function preferences($: Engine): Promise<{ base: string; wake: boolean }> {
  const config = await configText($)
  const port = (await $.env.get('TAKK_PORT')) || config.match(/^\s*port\s*=\s*(\d{1,5})\s*(?:#.*)?$/m)?.[1] || '7337'
  const local = `http://127.0.0.1:${/^\d{1,5}$/.test(port) ? port : '7337'}`
  // The Go service writes this section after the user answers. Read the
  // preferred destination from the local config before sending a credential.
  const setup = tableOf(config, 'setup')
  const domain = /^\s*address\s*=\s*"domain"[ \t]*(?:#.*)?$/m.test(setup)
    ? setup.match(/^\s*domain_origin\s*=\s*"(https:\/\/[a-z0-9-]+\.[a-z0-9-]+)"[ \t]*(?:#.*)?$/m)?.[1]
    : undefined
  return { base: domain || local, wake: !/^\s*wake\s*=\s*false\s*(?:#.*)?$/m.test(setup) }
}

/** The `hint.turns` and `hint.away_minutes` settings, with the defaults of internal/config. */
export async function hintThresholds($: Engine): Promise<{ turns: number; awayMinutes: number }> {
  const table = tableOf(await configText($), 'hint')
  const read = (key: string, fallback: number) => Number(table.match(new RegExp(`^\\s*${key}\\s*=\\s*(\\d{1,6})\\s*(?:#.*)?$`, 'm'))?.[1] ?? fallback)
  return { turns: read('turns', 3), awayMinutes: read('away_minutes', 5) }
}

/** The transcript is read from its end, in chunks under the 4 MiB limit of one read. */
const CHUNK = 4 * 1024 * 1024 - 1024
const CHUNKS = 4

/** Reads back until `isEnough`, the start of the file or the fourth chunk. */
export async function transcriptTail($: Engine, isEnough: (text: string) => boolean): Promise<string> {
  const { transcriptPath } = await $.session.info()
  if (!transcriptPath) return ''
  let end = (await $.fs.stat(transcriptPath)).size
  let text = ''
  for (let i = 0; i < CHUNKS && end > 0; i++) {
    const offset = Math.max(0, end - CHUNK)
    text = (await $.fs.read(transcriptPath, { offset, length: end - offset })) + text
    end = offset
    if (isEnough(text)) break
  }
  return text
}

/**
 * Adds a line to the service's server.log. It never creates the file: the
 * service refuses a log that is not private, so only the service makes it.
 */
export async function appendServerLog($: Engine, line: string): Promise<void> {
  const directory = await dataDir($)
  if (!directory) return
  await $.process.run(['sh', '-c', 'if [ -f "$2" ] && [ ! -L "$2" ]; then printf \'%s\\n\' "$1" >>"$2"; fi', 'sh', line, `${directory}/server.log`], { timeoutMs: 5_000 })
}

/** Mirrors resolveToken in cmd/takk/init.go. Never logged or stored. */
export async function findToken($: Engine): Promise<string | undefined> {
  const direct = await $.env.get('TAKK_TOKEN')
  if (direct) return direct
  const file = await $.env.get('TAKK_TOKEN_FILE')
  if (file) return readText($, file)
  const project = projectName(await $.session.cwd())
  if (!project) return undefined
  const dir = await dataDir($)
  return dir ? readText($, `${dir}/tokens/${project}.token`) : undefined
}

export async function request(
  $: Engine,
  base: string,
  token: string,
  method: string,
  path: string,
  body?: unknown,
): Promise<unknown> {
  const response = await $.http.fetch(`${base}/api/v1${path}`, {
    method,
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
    timeoutMs: HTTP_TIMEOUT_MS,
    redirect: 'manual',
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
  })
  if (!response.ok) throw new Error(`board unreachable (${response.status})`)
  return response.text ? JSON.parse(response.text) : {}
}

export async function connect($: Engine): Promise<Connection> {
  const token = await findToken($)
  if (!token) throw new Error(NO_CREDENTIAL)
  const { base, wake } = await preferences($)
  const board = (await request($, base, token, 'POST', '/boards/resolve', {})) as { id?: unknown }
  if (typeof board.id !== 'number') throw new Error('board did not resolve')
  return { base, token, boardId: board.id, wake }
}

export async function paneSnapshot($: Engine): Promise<PaneSnapshot> {
  const conn = await connect($)
  const snapshot = await request($, conn.base, conn.token, 'GET',
    `/boards/${conn.boardId}/items?include_closed=true&include_deferred=true&include_definitions=true&limit=100`) as Omit<PaneSnapshot, 'boardUrl'>
  return { ...snapshot, boardUrl: conn.base }
}

export async function setWakeClaim($: Engine, conn: Connection, claim: string, ids: number[], release: boolean): Promise<boolean> {
  const result = await request($, conn.base, conn.token, 'POST', '/inbox/wake-claim', {
    board_id: conn.boardId, notice_ids: ids, claim, release,
  }) as { changed?: number }
  return typeof result.changed === 'number' && result.changed > 0
}

function oneLine(text: string): string {
  return text.replace(/[\x00-\x1f\x7f-\x9f]+/g, ' ').trim()
}

/**
 * The band's update line, or nothing. The server says what is newer or what
 * failed. A server too old to say still has the launcher's failure file beside
 * it, and quickstart is the way to retry then.
 */
async function updateNotice($: Engine, conn: Connection): Promise<string | undefined> {
  try {
    const notice = (await request($, conn.base, conn.token, 'GET', '/release')) as {
      latest?: unknown; error?: unknown; command?: unknown
    }
    const { latest, error, command } = notice
    if (typeof latest !== 'string' || typeof command !== 'string') return undefined
    return oneLine(typeof error === 'string'
      ? `update to ${latest} failed · run ${command} · ${error}`
      : `${latest} is available · run ${command}`)
  } catch {
    const directory = await dataDir($)
    const failure = directory ? (await readText($, `${directory}/update-error`))?.match(/^(v\d+\.\d+\.\d+) (.+)/) : undefined
    return failure ? oneLine(`update to ${failure[1]} failed · run /${PRODUCT}:quickstart · ${failure[2]}`) : undefined
  }
}

/**
 * Open items the person can act on: todos, quiet custom kinds and actions
 * waiting on a trigger are not. Those actions are reported as `waiting`.
 */
async function itemCounts($: Engine, conn: Connection, byKind: Record<string, { open: number; ready?: number }>): Promise<Poll['counts']> {
  const held = Object.entries(byKind).filter(([kind, count]) => kind !== 'todo' && count.open > 0)
  const quiet = new Set<string>()
  // Todo is the only quiet built-in kind, so only custom kinds (namespace/name) need their definitions.
  if (held.some(([kind]) => kind.includes('/'))) {
    const { kinds } = (await request($, conn.base, conn.token, 'GET', `/boards/${conn.boardId}/kinds`)) as { kinds?: { key: string; quiet?: boolean }[] }
    for (const kind of kinds ?? []) if (kind.quiet) quiet.add(kind.key)
  }
  // `ready` is the open count without pending triggers.
  const actionable = (kind: string, count: { open: number; ready?: number }) => (kind === 'action' ? count.ready ?? count.open : count.open)
  const open = held.reduce((sum, [kind, count]) => sum + (quiet.has(kind) ? 0 : actionable(kind, count)), 0)
  const waiting = byKind.action ? byKind.action.open - actionable('action', byKind.action) : 0
  return { open, ...(waiting > 0 ? { waiting } : {}) }
}

/** Counts and pending notices. Throws when the board cannot be reached. */
export async function pollBoard($: Engine, conn: Connection): Promise<Poll> {
  const items = (await request($, conn.base, conn.token, 'GET', `/boards/${conn.boardId}/items?limit=1`)) as {
    counts?: { by_kind?: Record<string, { open: number; ready?: number }> }
  }
  const inbox = (await request($, conn.base, conn.token, 'GET', `/inbox?board_id=${conn.boardId}&limit=100`)) as {
    notices?: unknown
  }
  const kinds = items.counts?.by_kind
  if (!kinds || !Array.isArray(inbox.notices)) throw new Error('unexpected board response')
  const counts = await itemCounts($, conn, kinds)
  const notices = inbox.notices.flatMap(n => typeof n?.id === 'number' ? [{ id: n.id, claimed: n.wake_claimed === true }] : [])
  const update = await updateNotice($, conn)
  return { counts, notices, wake: conn.wake, ...(update ? { update } : {}) }
}

export async function healthy($: Engine): Promise<boolean> {
  try {
    const { base } = await preferences($)
    const response = await $.http.fetch(`${base}/healthz`, { timeoutMs: HTTP_TIMEOUT_MS, redirect: 'manual' })
    return response.status === 204
  } catch {
    return false
  }
}

/**
 * The CLI to run: the path `takk quickstart` recorded in the data directory
 * (so a checkout or plugin-managed install works with no PATH entry), else
 * `takk` on PATH.
 */
export async function cliPath($: Engine): Promise<string> {
  const directory = await dataDir($)
  const recorded = directory ? await readText($, `${directory}/cli-path`) : undefined
  return recorded?.startsWith('/') ? recorded : PRODUCT
}
