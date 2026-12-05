import { expect, test } from 'claude-code/testing'
import { backoffMs, projectName, Waker, WAKE_HINT, type Poll, type WakeEnv } from '../hooks/wake'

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

test('before the first answer a failure is connecting, and only a failed retry is offline, then it recovers', async () => {
  const { waker, log } = harness({ polls: [new Error('down'), new Error('down'), answered()] })
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 0, answered: 0, isOffline: false, isConnecting: true })
  await waker.tick() // inside the backoff window
  expect(log.published).toHaveLength(1)
  log.clock += backoffMs(1)
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 0, answered: 0, isOffline: true })
  log.clock += backoffMs(2)
  await waker.tick()
  expect(log.published.at(-1)).toEqual({ open: 3, answered: 0, isOffline: false })
})

test('a success ends connecting, and a later failure is offline at once with the last counts', async () => {
  const { waker, log } = harness({ polls: [new Error('down'), answered(), new Error('down')] })
  await waker.tick()
  log.clock += backoffMs(1)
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
