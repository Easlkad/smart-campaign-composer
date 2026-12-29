// The JSON shapes of backend/internal/campaign/progress.go.

export interface ChannelProgress {
  waiting: number
  sent: number
  failed: number
  skipped: number
  unknown: number
  reasons: Record<string, number>
}

export interface Progress {
  /** False until the scheduled start: nothing is counted before it. */
  started: boolean
  sms: ChannelProgress
  email: ChannelProgress
  finished: boolean
  stopped: boolean
}

export function countAll(channel: ChannelProgress): number {
  return channel.waiting + countDone(channel)
}

/** Every message that nobody will touch anymore, delivered or not. */
export function countDone(channel: ChannelProgress): number {
  return channel.sent + channel.failed + channel.skipped + channel.unknown
}
