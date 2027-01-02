// The JSON shapes of backend/internal/campaign/progress.go.

import type { Person } from '../campaign/campaign.ts'
import type { Variant } from '../content/variants.ts'

export interface ChannelProgress {
  /** Recipients whose message is still to be written. */
  preparing: number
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
  /** Known from the moment of the stop, whoever has stopped the campaign. */
  stopped_at: string | null
  stopped_by: Person | null
  /** Null until everything is sent, and when sending has never begun. */
  finished_at: string | null
}

export function countAll(channel: ChannelProgress): number {
  return countOpen(channel) + countDone(channel)
}

/** Every message that is still to be written or sent. */
export function countOpen(channel: ChannelProgress): number {
  return channel.preparing + channel.waiting
}

/** Every message that nobody will touch anymore, delivered or not. */
export function countDone(channel: ChannelProgress): number {
  return channel.sent + channel.failed + channel.skipped + channel.unknown
}

/** The skipped messages that the stop of the campaign has cancelled. */
export function countCancelled(channel: ChannelProgress): number {
  return channel.reasons.campaign_stopped ?? 0
}
