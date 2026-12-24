export type Status = {
  /** Items still open on the board. */
  open: number
  /** Actions waiting on a trigger, when there are any. */
  waiting?: number
  /** Answers waiting in the inbox, not yet acknowledged by the agent. */
  answered: number
  /** The last poll failed; counts are from the previous one. */
  isOffline: boolean
  /** No check has answered yet, and not enough have failed to call the board offline; the counts are not known. */
  isConnecting?: boolean
  /** The project has no board credential yet; the first board tool call registers it. */
  isNew?: boolean
  /** One line about a newer release or a failed update; absent with nothing to say. */
  update?: string
}

declare module 'claude-code' {
  interface PluginState {
    takk: {
      status: Status | null
      /** The load that owns wakes; an older load's late callback stands down. */
      boot: string
    }
  }
}
