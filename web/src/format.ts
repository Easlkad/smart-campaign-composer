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

/** For a wait that is counted down: 4 dakika 12 saniye */
export function formatDuration(totalSeconds: number): string {
  const minutes = Math.floor(totalSeconds / 60)
  const seconds = totalSeconds % 60
  return [minutes > 0 && `${minutes} dakika`, (seconds > 0 || minutes === 0) && `${seconds} saniye`].filter(Boolean).join(' ')
}
