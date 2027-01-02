const number = new Intl.NumberFormat('tr-TR')

export function formatNumber(value: number): string {
  return number.format(value)
}

export const turkeyZone = 'Europe/Istanbul'

const dateTime = new Intl.DateTimeFormat('tr-TR', { dateStyle: 'medium', timeStyle: 'short', timeZone: turkeyZone })

/** Always in Turkish time, also when the browser is somewhere else. */
export function formatDateTime(value: string): string {
  return dateTime.format(new Date(value))
}

const moment = new Intl.DateTimeFormat('tr-TR', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', timeZone: turkeyZone })
const year = new Intl.DateTimeFormat('tr-TR', { year: 'numeric', timeZone: turkeyZone })

/** Where there is little room: the year is written only when it is not the current one. */
export function formatMoment(value: string, now = new Date()): string {
  const date = new Date(value)
  return year.format(date) === year.format(now) ? moment.format(date) : dateTime.format(date)
}

/** From one moment to another one, or only one when both are written alike. */
export function formatMoments(from: string, to: string, now = new Date()): string {
  const [first, last] = [new Date(from), new Date(to)]
  const format = year.format(first) === year.format(now) ? moment : dateTime
  return format.formatRange(first, last)
}

/** For a wait that is counted down: 4 dakika 12 saniye */
export function formatDuration(totalSeconds: number): string {
  const minutes = Math.floor(totalSeconds / 60)
  const seconds = totalSeconds % 60
  return [minutes > 0 && `${minutes} dakika`, (seconds > 0 || minutes === 0) && `${seconds} saniye`].filter(Boolean).join(' ')
}
