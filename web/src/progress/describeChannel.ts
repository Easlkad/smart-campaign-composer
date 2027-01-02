import { formatNumber } from '../format.ts'
import { describeReasons } from './describeReasons.ts'
import { countAll, countCancelled, countDone, type ChannelProgress } from './progress.ts'

export interface ChannelDescription {
  /** How many messages the bar counts. */
  reached: number
  all: number
  summary: string
  numbers: { label: string; value: number }[]
  reasons: string[]
}

/**
 * While a campaign runs, the bar shows how much is left to do. In a stopped one
 * nothing is left, so it shows how many messages were sent instead.
 */
export function describeChannel(channel: ChannelProgress, stopped: boolean): ChannelDescription {
  const all = countAll(channel)
  const reached = stopped ? channel.sent : countDone(channel)
  const cancelled = stopped ? countCancelled(channel) : 0
  const { campaign_stopped, ...otherReasons } = channel.reasons
  return {
    reached,
    all,
    summary: `${formatNumber(reached)} / ${formatNumber(all)} ${stopped ? 'gönderildi' : 'tamamlandı'}`,
    numbers: [
      { label: 'Gönderildi', value: channel.sent },
      ...(stopped ? [{ label: 'İptal edildi', value: cancelled }] : []),
      // Only shown for the few seconds in which there is something to prepare.
      ...(channel.preparing > 0 ? [{ label: 'Hazırlanıyor', value: channel.preparing }] : []),
      // After a stop, only until the last messages are cancelled.
      ...(!stopped || channel.waiting > 0 ? [{ label: 'Bekliyor', value: channel.waiting }] : []),
      { label: 'Başarısız', value: channel.failed },
      { label: 'Atlandı', value: channel.skipped - cancelled },
      { label: 'Belirsiz', value: channel.unknown },
    ],
    // The cancelled messages have a number of their own.
    reasons: describeReasons(stopped ? otherReasons : channel.reasons),
  }
}
