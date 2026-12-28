const number = new Intl.NumberFormat('tr-TR')

export function formatNumber(value: number): string {
  return number.format(value)
}
