import { turkeyZone } from '../format.ts'

/** The same limit as maxScheduleAhead in backend/internal/campaign/approval.go. */
export const maxDaysAhead = 30
const dayMs = 24 * 60 * 60 * 1000

// Swedish dates look like the value of a datetime-local field.
const wallClock = new Intl.DateTimeFormat('sv-SE', { timeZone: turkeyZone, dateStyle: 'short', timeStyle: 'short' })
const offset = new Intl.DateTimeFormat('en-US', { timeZone: turkeyZone, timeZoneName: 'longOffset' })

/** What a clock in Turkey shows, for a datetime-local field: 2027-01-02T10:00 */
export function toTurkeyClock(time: number): string {
  return wallClock.format(time).replace(' ', 'T')
}

/** Reads a datetime-local field as Turkish time, wherever the browser is. */
export function fromTurkeyClock(text: string): number {
  const utcOffset = offset.formatToParts(Date.parse(`${text}Z`) || 0).find(({ type }) => type === 'timeZoneName')!.value
  return Date.parse(`${text}:00${utcOffset.replace('GMT', '')}`)
}

/** Tomorrow morning is a start that nobody chooses by accident. */
export function suggestStart(now: number): string {
  return `${toTurkeyClock(now + dayMs).slice(0, 10)}T10:00`
}

export function latestStart(now: number): number {
  return now + maxDaysAhead * dayMs
}

/** The server checks this again, with its own clock. */
export function findStartProblem(text: string, now: number): string | undefined {
  const start = fromTurkeyClock(text)
  if (Number.isNaN(start)) return 'Başlama tarihini ve saatini seçin.'
  if (start <= now) return 'Başlama saati geçmişte kaldı. İleri bir saat seçin.'
  if (start > latestStart(now)) return `En fazla ${maxDaysAhead} gün sonrası seçilebilir.`
  return undefined
}
