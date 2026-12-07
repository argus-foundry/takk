import { expect, test } from 'claude-code/testing'
import * as f from './fixtures/transcript'

const QUESTION = f.jsonl(f.typed(2), f.says(1, 'Should I merge it now?'))
const HINT = 'Consider using the Takk board if it makes sense to do so. Your question "Should I merge it now?" got no reply.'

/** A prompt as the engine raises it, with its provenance. */
const WAKE = (text: string, kind = 'task-notification') => ({ text, origin: { kind }, wait: false }) as any

function session($: any, on: any, options: { transcript?: string; config?: string; disabled?: string; unreadable?: boolean } = {}) {
  const seen = { contexts: [] as (readonly string[] | undefined)[], runs: [] as string[][], logs: [] as string[] }
  const files: Record<string, string> = { '/t.jsonl': options.transcript ?? QUESTION }
  if (options.config !== undefined) files['/d/config.toml'] = options.config
  on('env.get', (_: unknown, e: { name: string }) => ({ value: e.name === 'TAKK_DATA_DIR' ? '/d' : e.name === 'TAKK_PLUGIN_DISABLED' ? options.disabled : undefined }))
  on('session.info', () => ({ value: { transcriptPath: '/t.jsonl', platform: 'linux' } }))
  on('session.id', () => ({ value: 'session-1' }))
  on('clock.now', () => ({ value: f.NOW }))
  on('fs.stat', () => ({ value: { size: files['/t.jsonl']!.length, mtimeMs: 0, isFile: true, isDirectory: false, isLink: false } }))
  on('fs.read', (_: unknown, e: { path: string }) => {
    if (options.unreadable || files[e.path] === undefined) throw new Error('missing')
    return { value: files[e.path] }
  })
  on('process.run', (_: unknown, e: { argv: string[] }) => {
    seen.runs.push(e.argv)
    return { value: { exitCode: 0, stdout: '', stderr: '', isStdoutTruncated: false, isStderrTruncated: false } }
  })
  on('ui.log', (_: unknown, e: { text: string }) => {
    seen.logs.push(e.text)
    return { value: undefined }
  })
  on('prompt.submit', (_: unknown, e: { text: string; context?: readonly string[] }) => {
    seen.contexts.push(e.context)
    return { text: e.text, context: e.context }
  })
  return seen
}

test('an unattended turn gets the hint as context, with the prompt unchanged, and is logged', async ($, on) => {
  const seen = session($, on)
  const result = await $.prompt.submit(WAKE('task finished'))
  expect(result.text).toBe('task finished')
  expect(seen.contexts).toEqual([[HINT]])
  const line = '2026-12-06T12:00:00.000Z Board hint: trigger=unanswered session=session-1 origin=task-notification turns=1 away_minutes=2'
  expect(seen.logs).toEqual([`takk: ${line}`])
  expect(seen.runs.map(argv => argv.slice(-2))).toEqual([[line, '/d/server.log']])
})

test('the away thresholds come from the configuration file', async ($, on) => {
  const transcript = f.jsonl(f.typed(4), f.says(4, 'Started.'))
  const seen = session($, on, { transcript, config: 'port = 7337\n[hint]\nturns = 1\naway_minutes = 3 # short\n[setup]\nwake = true\n' })
  await $.prompt.submit(WAKE('go'))
  expect(seen.contexts[0]?.[0]).toContain('No message from the user in 1 turns (4 minutes).')
})

for (const [name, options] of [
  ['the defaults', { transcript: f.jsonl(f.typed(4), f.says(4, 'Started.')) }],
  ['an answered question', { transcript: f.jsonl(f.typed(2), f.says(1, 'Merge?'), f.typed(0.5)) }],
  ['a disabled plugin', { disabled: '1' }],
  ['an unreadable transcript', { unreadable: true }],
] as const) {
  test(`${name}: the prompt passes through with no hint and no log`, async ($, on) => {
    const seen = session($, on, options)
    expect((await $.prompt.submit(WAKE('go'))).text).toBe('go')
    expect(seen.contexts).toEqual([undefined])
    expect(seen.runs).toEqual([])
    expect(seen.logs).toEqual([])
  })
}

test('a prompt someone sent through the host, or delivered into a running turn, gets no hint', async ($, on) => {
  const seen = session($, on)
  await $.prompt.submit(WAKE('typed', 'composer'))
  await $.prompt.submit(WAKE('hosted', 'sdk'))
  await $.prompt.submit({ ...WAKE('into the turn'), turnId: 't1' })
  expect(seen.contexts).toEqual([undefined, undefined, undefined])
})
