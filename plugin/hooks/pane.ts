// Pure helpers for driving the desktop app's built-in browser pane. The pane's
// tool results are free-form (JSON in a text block, structured content or
// plain lines), so these readers are tolerant and answer "nothing" rather than
// guess. Nothing here touches `$`, and nothing returns a URL to a caller that
// could show it: the review link stays inside the opener.

/** A tab id as the browser server spelled it (`raw`, to hand back unchanged) and as a string to compare. */
export type TabRef = { id: string; raw: number | string }

export type Tab = TabRef & { url: string; title: string }

type Result = { content?: readonly { type: string; text?: string }[]; structuredContent?: unknown }

/** The text blocks of a tool result, joined. */
export function textOf(result: Result): string {
  return (result.content ?? []).map(block => (block.type === 'text' ? (block.text ?? '') : '')).join('\n')
}

function jsonValues(result: Result): unknown[] {
  const values: unknown[] = []
  if (result.structuredContent !== undefined) values.push(result.structuredContent)
  for (const block of result.content ?? []) {
    if (block.type !== 'text' || block.text === undefined) continue
    const parsed = parseJson(block.text)
    if (parsed !== undefined) values.push(parsed)
  }
  return values
}

/** JSON as is, else the first object or array inside the text (a server may add a line before or after it). */
export function parseJson(text: string): unknown {
  try {
    return JSON.parse(text)
  } catch {
    const start = text.search(/[[{]/)
    const end = Math.max(text.lastIndexOf('}'), text.lastIndexOf(']'))
    if (start < 0 || end <= start) return undefined
    try {
      return JSON.parse(text.slice(start, end + 1))
    } catch {
      return undefined
    }
  }
}

/** The address a tab object carries under any key that names a URL (`url`, `tabUrl`, `pageUrl`…), else any string value that is a link. */
function urlOf(object: Record<string, unknown>): string | undefined {
  for (const [key, value] of Object.entries(object)) if (/url|href|link|address/i.test(key) && typeof value === 'string') return value
  for (const value of Object.values(object)) if (typeof value === 'string' && /^https?:\/\//.test(value)) return value
  return undefined
}

const titleOf = (object: Record<string, unknown>): string => {
  for (const [key, value] of Object.entries(object)) if (/title|name/i.test(key) && typeof value === 'string') return value
  return ''
}

function walk(value: unknown, visit: (object: Record<string, unknown>) => void, depth = 0): void {
  if (depth > 6 || value === null || typeof value !== 'object') return
  if (Array.isArray(value)) {
    for (const item of value) walk(item, visit, depth + 1)
    return
  }
  const object = value as Record<string, unknown>
  visit(object)
  for (const child of Object.values(object)) walk(child, visit, depth + 1)
}

/** A tab id of any spelling: a number, or a non-empty token of word characters (numeric or not). */
const idOf = (value: unknown): TabRef | undefined =>
  typeof value === 'number' || (typeof value === 'string' && /^[\w.:-]{1,80}$/.test(value)) ? { id: String(value), raw: value } : undefined

/** The tab id a `preview_start` result names, if it names one. */
export function tabIdOf(result: Result): TabRef | undefined {
  let found: TabRef | undefined
  for (const value of jsonValues(result)) {
    walk(value, object => {
      found ??= idOf(object.tabId)
    })
  }
  const text = /tab[_ ]?id["']?\s*[:=]?\s*["']?([\w.:-]{1,80})/i.exec(textOf(result))?.[1]
  return found ?? (text === undefined ? undefined : { id: text, raw: /^\d+$/.test(text) ? Number(text) : text })
}

/** The open tabs a `tabs_context` result lists. */
export function tabsOf(result: Result): Tab[] {
  const tabs = new Map<string, Tab>()
  for (const value of jsonValues(result)) {
    walk(value, object => {
      // An object that names a tab id is a tab even with no readable address (its url
      // is then empty, so it is never taken for Decide); a bare `id` needs an address.
      const named = idOf(object.tabId) ?? idOf(object.tab_id) ?? idOf(object.tabID)
      const url = urlOf(object)
      const ref = named ?? (url === undefined ? undefined : idOf(object.id))
      if (ref !== undefined) tabs.set(ref.id, { ...ref, url: url ?? '', title: titleOf(object) })
    })
  }
  if (tabs.size > 0) return [...tabs.values()]
  for (const chunk of textOf(result).split(/(?=tab[_ ]?id["']?\s*[:=])/i)) {
    const id = /^tab[_ ]?id["']?\s*[:=]?\s*["']?([\w.:-]{1,80})/i.exec(chunk)?.[1]
    const url = /https?:\/\/[^\s"'<>)]+/.exec(chunk)?.[0]
    if (id !== undefined) tabs.set(id, { id, raw: /^\d+$/.test(id) ? Number(id) : id, url: url ?? '', title: '' })
  }
  return [...tabs.values()]
}

/** True when `tabUrl` is a Decide page on the same origin as `link`. */
export function isDecideTab(tabUrl: string, link: string): boolean {
  try {
    const tab = new URL(tabUrl)
    return tab.origin === new URL(link).origin && tab.pathname.startsWith('/decide')
  } catch {
    return false
  }
}

/** True once the page's own script ran: the one-use ticket left the address bar. */
export function ticketConsumed(tabUrl: string): boolean {
  return !/[#?&]ticket=/.test(tabUrl)
}

/** True once Decide drew something past its loading placeholder. */
export function pageRendered(pageText: string): boolean {
  return pageText.trim().length > 0 && !/Loading boards/i.test(pageText)
}

const KEY_WORDS = new Set(['tabId', 'tab_id', 'id', 'url', 'title', 'tabs', 'active', 'index', 'windowId', 'status', 'success', 'error'])

/** Letters become `a` and digits `9`, so an id's format shows but its content does not. */
export function mask(text: string): string {
  return text.replace(/[A-Za-z]/g, 'a').replace(/\d/g, '9')
}

function urlShape(url: string): string {
  return `url(${/^https:/.test(url) ? 'https' : /^http:/.test(url) ? 'http' : 'other'}${/[#?]/.test(url) ? ',query-or-fragment' : ''}${/\/decide/.test(url) ? ',decide-path' : ''})`
}

function valueShape(value: unknown, key: string, depth = 0): string {
  if (depth > 5) return '…'
  if (typeof value === 'string') {
    if (/url|href|link|address/i.test(key) || /^https?:\/\//.test(value)) return urlShape(value)
    return /id$/i.test(key) ? `str:${mask(value).slice(0, 40)}` : `str(${value.length})`
  }
  if (typeof value === 'number') return /id$/i.test(key) ? 'num' : 'num'
  if (typeof value === 'boolean' || value === null) return String(value)
  if (Array.isArray(value)) return `[${value.length}]${value.length > 0 ? ' of ' + valueShape(value[0], key, depth + 1) : ''}`
  if (typeof value === 'object') {
    return `{${Object.entries(value as Record<string, unknown>).slice(0, 20).map(([k, v]) => `${k}:${valueShape(v, k, depth + 1)}`).join(',')}}`
  }
  return typeof value
}

function textShape(text: string): string {
  const lines = text.split('\n').filter(line => line.trim() !== '').slice(0, 24)
  return lines
    .map(line => {
      // Key names of a JSON-looking line are the server's field names, so they stay; values are masked.
      const keyed = /^(\s*"[\w.-]{1,40}"\s*:\s*)(.*)$/.exec(line)
      const [key, value] = keyed ? [keyed[1]!.trim(), keyed[2]!] : ['', line]
      const shaped = value.replace(/https?:\/\/\S+/g, match => urlShape(match))
      return `${key}${shaped.split(/(\s+)/).map(word => (KEY_WORDS.has(word.replace(/\W/g, '')) || /^\s+$/.test(word) ? word : mask(word))).join('')}`.slice(0, 100)
    })
    .join(' | ')
}

/**
 * The structure of a tool result, with every value masked: key names, types,
 * lengths and the format of ids, never the content. It can go in a log without
 * leaking a link, ticket, title or someone else's tab.
 */
export function shapeOf(result: Result): string {
  const parts: string[] = []
  if (result.structuredContent !== undefined) parts.push(`structured=${valueShape(result.structuredContent, '')}`)
  for (const block of result.content ?? []) {
    if (block.type !== 'text' || block.text === undefined) {
      parts.push(`block:${block.type}`)
      continue
    }
    const parsed = parseJson(block.text)
    parts.push(parsed === undefined ? `text(${block.text.length})=${textShape(block.text)}` : `json=${valueShape(parsed, '')}`)
  }
  return parts.join(' ').slice(0, 900)
}

export type PaneVisibility = 'displayed' | 'hidden' | 'not-open'

/** Removes links, ticket tokens and fragments from free text before it can be logged. */
function scrub(text: string): string {
  return text.replace(/https?:\/\/\S+/g, 'url').replace(/ticket=\S*/gi, '…').replace(/#\S*/g, '')
}

/** The text of a result outside its JSON: the line a tool adds after the data, URLs removed. */
export function trailingNote(result: Result): string {
  const text = textOf(result)
  const start = text.search(/[[{]/)
  const end = Math.max(text.lastIndexOf('}'), text.lastIndexOf(']'))
  const outside = start >= 0 && end > start ? `${text.slice(0, start)}\n${text.slice(end + 1)}` : text
  // Free text from another tool: links, anything quoted (a page title) and any ticket token are removed.
  return scrub(outside.split('\n').map(line => line.trim()).filter(Boolean).join(' ')).replace(/(["'`]).*?\1/g, '…').slice(0, 160)
}

/**
 * Whether the Browser pane is on screen, from the sentence `tabs_context`
 * ends with. Unknown wording answers undefined, never a guess.
 */
export function paneVisibility(result: Result): PaneVisibility | undefined {
  // The structured field is exact: a browser that says it is not open is not open.
  for (const value of jsonValues(result)) {
    const open = value !== null && typeof value === 'object' ? (value as Record<string, unknown>).browserOpen : undefined
    if (open === false) return 'not-open'
  }
  const note = trailingNote(result)
  if (/not (?:currently )?(?:open|showing|visible|displayed)|is closed|no browser pane/i.test(note)) return 'not-open'
  if (/\bhidden\b|\bbehind\b|not in view/i.test(note)) return 'hidden'
  if (/\b(?:displayed|visible|showing|shown|in view)\b/i.test(note)) return 'displayed'
  return undefined
}

/**
 * What a page's network and console reported, with every link reduced to its
 * path (no host, query or fragment) and each line cut short, so a log can say
 * which assets failed without carrying a ticket or a link.
 */
export function assetReport(network: Result, consoleResult: Result): string {
  const lines = (result: Result) => textOf(result).split('\n').map(line => line.trim()).filter(Boolean)
  const requests = lines(network).flatMap(line => {
    const link = /https?:\/\/[^\s"'<>)]+/.exec(line)?.[0]
    if (link === undefined) return []
    let path = '?'
    try {
      path = new URL(link).pathname
    } catch {
      // keep the placeholder
    }
    const rest = line.replace(/https?:\/\/[^\s"'<>)]+/g, '').replace(/[#?]\S*/g, '').replace(/\s+/g, ' ').trim()
    return [`${path} ${rest}`.slice(0, 90)]
  }).slice(0, 14)
  const messages = lines(consoleResult).map(line => scrub(line.replace(/https?:\/\/[^\s"'<>)]+/g, link => { try { return new URL(link).pathname } catch { return 'url' } })).slice(0, 120)).slice(0, 6)
  return `requests: ${requests.length ? requests.join(' | ') : '(none read)'}; console: ${messages.length ? messages.join(' | ') : '(none read)'}`
}

/**
 * The host a link points at, only when it is one the pane loads Decide's
 * styles and scripts from: loopback (`localhost`, `127.0.0.1`, `[::1]`) or a
 * local-development name (`*.localhost`, `*.test`). That rule is inferred from
 * the pane blocking the subresources of other hosts, not read from the app.
 */
export function paneHost(link: string): { host: string; allowed: boolean } | undefined {
  try {
    const { protocol, hostname } = new URL(link)
    if (!/^https?:$/.test(protocol)) return undefined
    return { host: hostname, allowed: ['localhost', '127.0.0.1', '[::1]'].includes(hostname) || /\.(localhost|test)$/.test(hostname) }
  } catch {
    return undefined
  }
}

/** True when the pane can load the link's page with its styles and scripts. */
export function isLoopbackLink(link: string): boolean {
  return paneHost(link)?.allowed === true
}
