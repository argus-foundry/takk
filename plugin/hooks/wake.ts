// Pure board polling and wake logic. It never touches `$`, so it is testable
// without the engine and cannot be tricked into awaiting delivery in a hook.

/** The fixed hint submitted on a wake. It carries no human-authored text. */
export const WAKE_HINT =
  'New answers are waiting on the board. Call board_answers to read them, act on them, then acknowledge each handled notice with board_acknowledge.'

export const POLL_MS = 5_000
export const MAX_BACKOFF_MS = 60_000
/** Until the first answer the board is retried this often, not on the exponential backoff, so a slow start is noticed within a second of the board being ready. */
export const STARTUP_RETRY_MS = 1_000
/** Fast startup retries before the exponential backoff takes over. */
export const STARTUP_ATTEMPTS = 30
/** How long failed checks before the first answer still read as "connecting" rather than offline. */
export const CONNECT_GRACE_MS = 10_000
/** The failure message of a project with no credential yet; connect.ts throws it. */
export const NO_CREDENTIAL = 'no board credential'
/** What the first answer cost, for a log line that says where startup time went. */
export type Connected = { afterMs: number; checks: number; lastFailure: string | undefined }
export type Notice = { id: number; claimed?: boolean }
export type Counts = { open: number; waiting?: number }
export type Poll = { counts: Counts; notices: Notice[]; wake?: boolean; update?: string }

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
  publish(status: { open: number; waiting?: number; answered: number; isOffline: boolean; isConnecting?: boolean; isNew?: boolean; update?: string }): Promise<void>
  /** Reserve a wake without acknowledging the notice. */
  claim(ids: number[]): Promise<boolean>
  release(ids: number[]): Promise<void>
  /** Called once, on the first answer after startup. */
  connected?(info: Connected): Promise<void>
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
  private last: { open: number; waiting?: number; answered: number; update?: string } = { open: 0, answered: 0 }
  private hasAnswered = false
  private firstCheckAt: number | undefined
  private checks = 0
  private lastFailure: string | undefined

  constructor(private readonly env: WakeEnv) {}

  fence(): void {
    this.fenced = true
  }

  /** True once any check has answered, so a startup retry timer can stop. */
  get isAnswered(): boolean {
    return this.hasAnswered
  }

  get isFenced(): boolean {
    return this.fenced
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
    const firstCheckAt = (this.firstCheckAt ??= this.env.now())
    this.checks += 1
    try {
      polled = await this.env.poll()
    } catch (error) {
      this.failures += 1
      this.lastFailure = error instanceof Error ? error.message.slice(0, 80) : 'failed'
      const startup = !this.hasAnswered && this.failures <= STARTUP_ATTEMPTS
      this.notBefore = this.env.now() + (startup ? STARTUP_RETRY_MS : backoffMs(this.hasAnswered ? this.failures : this.failures - STARTUP_ATTEMPTS))
      // Before the first answer the board is not known yet, not offline: show
      // that until a retry has failed too.
      // A project that has never used the board has no credential yet: the first board tool
      // call registers it. That is a state to name, not a connection that is slow or offline.
      if (!this.hasAnswered && this.lastFailure === NO_CREDENTIAL) {
        if (await this.current()) await this.env.publish({ open: 0, answered: 0, isOffline: false, isNew: true })
        return
      }
      const isConnecting = !this.hasAnswered && this.env.now() - firstCheckAt < CONNECT_GRACE_MS
      if (await this.current()) await this.env.publish(isConnecting ? { ...this.last, isOffline: false, isConnecting } : { ...this.last, isOffline: true })
      return
    }
    this.failures = 0
    this.notBefore = 0
    const first = !this.hasAnswered
    this.hasAnswered = true
    if (!(await this.current())) return
    if (first) await this.env.connected?.({ afterMs: this.env.now() - firstCheckAt, checks: this.checks, lastFailure: this.lastFailure }).catch(() => undefined)
    this.last = { ...polled.counts, answered: polled.notices.length, ...(polled.update ? { update: polled.update } : {}) }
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
