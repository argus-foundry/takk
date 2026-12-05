// Pure board polling and wake logic. It never touches `$`, so it is testable
// without the engine and cannot be tricked into awaiting delivery in a hook.

/** The fixed hint submitted on a wake. It carries no human-authored text. */
export const WAKE_HINT =
  'New answers are waiting on the board. Call board_answers to read them, act on them, then acknowledge each handled notice with board_acknowledge.'

export const POLL_MS = 5_000
export const MAX_BACKOFF_MS = 60_000
/** Failed checks before the first answer that it takes to call the board offline: one retry, so a slow first start does not flash it. */
export const CONNECT_ATTEMPTS = 2
export type Notice = { id: number; claimed?: boolean }
export type Counts = { open: number }
export type Poll = { counts: Counts; notices: Notice[]; wake?: boolean }

export interface WakeEnv {
  /** Fetch the board counts and pending notices; throws when unreachable. */
  poll(): Promise<Poll>
  /** Idle, empty composer, no dialog or running turn. */
  isIdle(): Promise<boolean>
  /** Submit the hint. False means the engine refused it. */
  submit(text: string): Promise<boolean>
  /** True while this load still owns the wake (no later load has started). */
  isCurrent(): Promise<boolean>
  now(): number
  /** Persist the status for the band. */
  publish(status: { open: number; answered: number; isOffline: boolean; isConnecting?: boolean }): Promise<void>
  /** Reserve a wake without acknowledging the notice. */
  claim(ids: number[]): Promise<boolean>
  release(ids: number[]): Promise<void>
}

export function backoffMs(failures: number): number {
  if (failures <= 0) return 0
  return Math.min(MAX_BACKOFF_MS, POLL_MS * 2 ** (failures - 1))
}

/**
 * One load of the mod owns one Waker. `fence` ends it on reload, so a callback
 * that returns later cannot submit a hint.
 */
export class Waker {
  private running = false
  private failures = 0
  private notBefore = 0
  private fenced = false
  private last = { open: 0, answered: 0 }
  private hasAnswered = false

  constructor(private readonly env: WakeEnv) {}

  fence(): void {
    this.fenced = true
  }

  /** Single flight: a poll in progress absorbs overlapping ticks. */
  async tick(): Promise<void> {
    if (this.running || this.fenced || this.env.now() < this.notBefore) return
    this.running = true
    try {
      await this.once()
    } finally {
      this.running = false
    }
  }

  private async once(): Promise<void> {
    let polled: Poll
    try {
      polled = await this.env.poll()
    } catch {
      this.failures += 1
      this.notBefore = this.env.now() + backoffMs(this.failures)
      // Before the first answer the board is not known yet, not offline: show
      // that until a retry has failed too.
      const isConnecting = !this.hasAnswered && this.failures < CONNECT_ATTEMPTS
      if (await this.current()) await this.env.publish(isConnecting ? { ...this.last, isOffline: false, isConnecting } : { ...this.last, isOffline: true })
      return
    }
    this.failures = 0
    this.notBefore = 0
    this.hasAnswered = true
    if (!(await this.current())) return
    this.last = { open: polled.counts.open, answered: polled.notices.length }
    await this.env.publish({ ...this.last, isOffline: false })
    if (polled.wake === false) return

    const fresh = polled.notices.filter(n => !n.claimed).map(n => n.id)
    if (fresh.length === 0) return
    if (!(await this.env.isIdle()) || !(await this.current())) return
    // Record the attempt before submitting: an uncertain outcome is never
    // retried, and the notice stays in the inbox for the next pull.
    if (!(await this.env.claim(fresh))) return
    if (!(await this.current()) || !(await this.env.isIdle()) || !(await this.current())) {
      await this.env.release(fresh)
      return
    }
    if (!(await this.current())) return
    try {
      // A refusal means nothing entered, so the notice may wake again later.
      if (!(await this.env.submit(WAKE_HINT))) await this.env.release(fresh)
    } catch {
      // Unknown result: do not resubmit.
    }
  }

  private async current(): Promise<boolean> {
    if (!this.fenced && !(await this.env.isCurrent())) this.fenced = true
    return !this.fenced
  }
}

/** Mirrors the project-name rule of the init command. */
export function projectName(dir: string): string {
  const base = dir.replace(/\/+$/, '').split('/').pop() ?? ''
  const name = base.replace(/[^A-Za-z0-9_-]+/g, '-').replace(/^[-_]+|[-_]+$/g, '')
  return name.slice(0, 100)
}
