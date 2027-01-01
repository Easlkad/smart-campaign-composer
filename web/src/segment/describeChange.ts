import { formatNumber } from '../format.ts'

const percent = new Intl.NumberFormat('tr-TR', { style: 'percent', maximumFractionDigits: 1 })
const smallestShown = 0.001

/** Compares two audiences, such as "318 kişi arttı (%50,5)". */
export function describeChange(before: number, after: number): string {
  if (before === after) {
    return 'kişi sayısı değişmedi'
  }
  const difference = Math.abs(after - before)
  const change = `${formatNumber(difference)} kişi ${after > before ? 'arttı' : 'azaldı'}`
  if (before === 0) {
    return change // There is no percentage of nothing.
  }
  const share = difference / before
  return `${change} (${share < smallestShown ? '%0,1’den az' : percent.format(share)})`
}
