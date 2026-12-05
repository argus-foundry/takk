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
    try {
      values.push(JSON.parse(block.text))
    } catch {
      // Plain text; the line readers below handle it.
    }
  }
  return values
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
      const ref = idOf(object.tabId) ?? idOf(object.tab_id) ?? idOf(object.tabID) ?? idOf(object.id)
      if (ref !== undefined && typeof object.url === 'string') {
        tabs.set(ref.id, { ...ref, url: object.url, title: typeof object.title === 'string' ? object.title : '' })
      }
    })
  }
  if (tabs.size > 0) return [...tabs.values()]
  for (const line of textOf(result).split('\n')) {
    const id = /(?:tab[_ ]?id|\bid)["']?\s*[:=]?\s*["']?([\w.:-]{1,80})/i.exec(line)?.[1]
    const url = /https?:\/\/[^\s"'<>)]+/.exec(line)?.[0]
    if (id !== undefined && url !== undefined) tabs.set(id, { id, raw: /^\d+$/.test(id) ? Number(id) : id, url, title: '' })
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
    if (key === 'url') return urlShape(value)
    return /id$/i.test(key) ? `str:${mask(value).slice(0, 40)}` : `str(${value.length})`
  }
  if (typeof value === 'number') return /id$/i.test(key) ? 'num' : 'num'
  if (typeof value === 'boolean' || value === null) return String(value)
  if (Array.isArray(value)) return `[${value.length}]${value.length > 0 ? ' of ' + valueShape(value[0], key, depth + 1) : ''}`
  if (typeof value === 'object') {
    return `{${Object.entries(value as Record<string, unknown>).slice(0, 12).map(([k, v]) => `${k}:${valueShape(v, k, depth + 1)}`).join(',')}}`
  }
  return typeof value
}

function textShape(text: string): string {
  const lines = text.split('\n').filter(line => line.trim() !== '').slice(0, 6)
  return lines
    .map(line => line.replace(/https?:\/\/\S+/g, match => urlShape(match)).split(/(\s+)/).map(word => (KEY_WORDS.has(word.replace(/\W/g, '')) ? word : /^\s+$/.test(word) ? word : mask(word))).join('').slice(0, 100))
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
    try {
      parts.push(`json=${valueShape(JSON.parse(block.text), '')}`)
    } catch {
      parts.push(`text(${block.text.length})=${textShape(block.text)}`)
    }
  }
  return parts.join(' ').slice(0, 600)
}
