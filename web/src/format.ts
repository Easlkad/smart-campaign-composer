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
