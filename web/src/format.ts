const number = new Intl.NumberFormat('tr-TR')

export function formatNumber(value: number): string {
  return number.format(value)
}

const dateTime = new Intl.DateTimeFormat('tr-TR', { dateStyle: 'medium', timeStyle: 'short' })

export function formatDateTime(value: string): string {
  return dateTime.format(new Date(value))
}
