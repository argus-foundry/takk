import { expect, test } from 'claude-code/testing'
import { backoffMs, CONNECT_GRACE_MS, projectName, STARTUP_RETRY_MS, Waker, WAKE_HINT, type Poll, type WakeEnv } from '../hooks/wake'

function harness(over: Partial<WakeEnv> & { polls?: Array<Poll | Error> } = {}) {
  const log = { submits: [] as string[], published: [] as unknown[], woken: [] as number[], clock: 1_000 }
  const polls = over.polls ?? []
  const env: WakeEnv = {
    poll: async () => {
      const next = polls.length > 1 ? polls.shift()! : polls[0]!
      if (next instanceof Error) throw next
      return next
    },
    isIdle: async () => true,
    isCurrent: async () => true,
    submit: async text => {
      log.submits.push(text)
      return true
    },
    now: () => log.clock,
    publish: async s => {
      log.published.push(s)
    },
    claim: async ids => {
      const fresh = ids.filter(id => !log.woken.includes(id))
      log.woken.push(...fresh)
      return fresh.length > 0
    },
    release: async ids => {
      log.woken = log.woken.filter(id => !ids.includes(id))
    },
    ...over,
  }
  return { env, log, waker: new Waker(env) }
}

const answered = (...ids: number[]): Poll => ({ counts: { open: 3 }, notices: ids.map(id => ({ id })) })

test('an answer wakes the idle session once with the fixed hint', async () => {
  const { waker, log } = harness({ polls: [answered(7)] })
  await waker.tick()
  await waker.tick()
  expect(log.submits).toEqual([WAKE_HINT])
  expect(log.woken).toEqual([7])
  expect(log.published[0]).toEqual({ open: 3, answered: 1, isOffline: false })
})

test('disabling wake leaves pending answers visible without claiming them', async () => {
  const { waker, log } = harness({ polls: [{ ...answered(7), wake: false }, answered(7)] })
  await waker.tick()
  expect(log.published[0]).toEqual({ open: 3, answered: 1, isOffline: false })
  expect(log.woken).toEqual([])
  expect(log.submits).toEqual([])
  await waker.tick()
  expect(log.submits).toEqual([WAKE_HINT])
})

test('the hint carries no human-authored text', async () => {
  expect(WAKE_HINT).not.toMatch(/[{}<>]/)
  expect(WAKE_HINT).toContain('board_answers')
})

test('a busy session waits, then wakes when idle, without acknowledging', async () => {
  let idle = false
  const { waker, log } = harness({ polls: [answered(1)], isIdle: async () => idle })
  await waker.tick()
  expect(log.submits).toEqual([])
  expect(log.woken).toEqual([])
  idle = true
  await waker.tick()
  expect(log.submits).toHaveLength(1)
})

test('a new notice wakes again, an old one does not', async () => {
  const { waker, log } = harness({ polls: [answered(1), answered(1, 2)] })
  await waker.tick()
  await waker.tick()
  expect(log.submits).toHaveLength(2)
  expect(log.woken).toEqual([1, 2])
})

test('a refused submit lets the notice wake again', async () => {
  let accept = false
  const { waker, log } = harness({ polls: [answered(1)], submit: async () => accept })
  await waker.tick()
  expect(log.woken).toEqual([])
  accept = true
  await waker.tick()
  expect(log.woken).toEqual([1])
})

test('an uncertain submit is never retried', async () => {
  let calls = 0
  const { waker, log } = harness({
    polls: [answered(1)],
    submit: async () => {
      calls += 1
      throw new Error('lost')
    },
  })
  await waker.tick()
  await waker.tick()
  expect(calls).toBe(1)
  expect(log.woken).toEqual([1])
})

test('a stale load cannot submit after a reload', async () => {
  let current = true
  const { waker, log } = harness({ polls: [answered(1)], isCurrent: async () => current })
  current = false
  await waker.tick()
  expect(log.submits).toEqual([])
  current = true
  await waker.tick()
  expect(log.submits).toEqual([])
})

test('a reload while saving the wake claim prevents the stale submit', async () => {
  let current = true
  const { waker, log } = harness({
    polls: [answered(1)],
    isCurrent: async () => current,
    claim: async () => { current = false; return true },
  })
  await waker.tick()
  expect(log.submits).toEqual([])
})

test('a fenced waker stops polling and submitting', async () => {
  const { waker, log } = harness({ polls: [answered(1)] })
  waker.fence()
  await waker.tick()
  expect(log.published).toEqual([])
})

test('an in-flight poll absorbs overlapping ticks', async () => {
  let polls = 0
  let release: () => void = () => {}
  const gate = new Promise<void>(r => (release = r))
  const { waker } = harness({
    poll: async () => {
      polls += 1
      await gate
      return answered()
    },
  })
  const first = waker.tick()
  await waker.tick()
  release()
  await first
  expect(polls).toBe(1)
})

test('before the first answer failures are connecting for the grace period, then offline, then it recovers', async () => {
  const { waker, log } = harness({ polls: [new Error('down'), new Error('down'), answered()] })
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 0, answered: 0, isOffline: false, isConnecting: true })
  await waker.tick() // inside the one-second startup retry window
  expect(log.published).toHaveLength(1)
  log.clock += CONNECT_GRACE_MS
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 0, answered: 0, isOffline: true })
  log.clock += STARTUP_RETRY_MS
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 3, answered: 0, isOffline: false })
})

test('a project with no credential yet is named as new, never connecting or offline, and connects once registered', async () => {
  const { waker, log } = harness({ polls: [new Error('no board credential'), new Error('no board credential'), answered()] })
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 0, answered: 0, isOffline: false, isNew: true })
  log.clock += CONNECT_GRACE_MS * 3 // far past the connecting grace period
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 0, answered: 0, isOffline: false, isNew: true })
  log.clock += STARTUP_RETRY_MS
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 3, answered: 0, isOffline: false })
})

/** Ticks once a second, as the mod's startup timer does, until the board answers; returns when. */
async function connectedAt(readyAtMs: number) {
  const log = { published: [] as { isOffline: boolean; isConnecting?: boolean }[], clock: 0, connected: undefined as { afterMs: number; checks: number; lastFailure: string | undefined } | undefined }
  const env: WakeEnv = {
    poll: async () => {
      if (log.clock < readyAtMs) throw new Error('board unreachable (503)')
      return answered()
    },
    isIdle: async () => true,
    isCurrent: async () => true,
    submit: async () => true,
    now: () => log.clock,
    publish: async s => {
      log.published.push(s)
    },
    claim: async () => true,
    release: async () => {},
    connected: async info => {
      log.connected = info
    },
  }
  const waker = new Waker(env)
  while (!waker.isAnswered && log.clock < 120_000) {
    await waker.tick()
    log.clock += 100
  }
  return { at: log.clock - 100, log }
}

test('startup connects within a second of the board being ready, not on the exponential backoff', async () => {
  for (const readyAt of [0, 1_000, 3_000, 8_000, 16_000, 25_000]) {
    const { at } = await connectedAt(readyAt)
    expect(at).toBeGreaterThanOrEqual(readyAt)
    expect(at).toBeLessThanOrEqual(readyAt + STARTUP_RETRY_MS)
  }
})

test('a slow start says where the time went, with the last failure and no more', async () => {
  const { log } = await connectedAt(12_000)
  expect(log.connected).toMatchObject({ lastFailure: 'board unreachable (503)' })
  expect(log.connected?.afterMs).toBeGreaterThanOrEqual(12_000)
  expect(log.connected?.checks).toBeGreaterThan(10)
  // Offline showed only once the grace period ran out, and the board then recovered.
  expect(log.published.some(s => s.isConnecting)).toBe(true)
  expect(log.published.some(s => s.isOffline)).toBe(true)
})

test('a success ends connecting, and a later failure is offline at once with the last counts', async () => {
  const { waker, log } = harness({ polls: [new Error('down'), answered(), new Error('down')] })
  await waker.tick()
  log.clock += STARTUP_RETRY_MS
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 3, answered: 0, isOffline: false })
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 3, answered: 0, isOffline: true })
})

test('backoff doubles to a ceiling', async () => {
  expect(backoffMs(0)).toBe(0)
  expect(backoffMs(1)).toBe(5_000)
  expect(backoffMs(2)).toBe(10_000)
  expect(backoffMs(20)).toBe(60_000)
})

test('project names match the command line tool', async () => {
  expect(projectName('/a/b/takk')).toBe('takk')
  expect(projectName('/a/My Project!')).toBe('My-Project')
  expect(projectName('/a/..weird..')).toBe('weird')
  expect(projectName('/a/' + 'x'.repeat(300))).toBe('x'.repeat(100))
  expect(projectName('/')).toBe('')
})
