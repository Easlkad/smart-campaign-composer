// The JSON shapes of backend/internal/campaign/progress.go.

import type { Variant } from '../content/variants.ts'

export interface ChannelProgress {
  waiting: number
  sent: number
  failed: number
  skipped: number
  unknown: number
  reasons: Record<string, number>
}

export interface ChannelsProgress {
  sms: ChannelProgress
  email: ChannelProgress
}

export interface Progress {
  /** False until the scheduled start: nothing is counted before it. */
  started: boolean
  sms: ChannelProgress
  email: ChannelProgress
  /** The same numbers for each text of an A/B test, null without one. */
  variants: Record<Variant, ChannelsProgress> | null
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
