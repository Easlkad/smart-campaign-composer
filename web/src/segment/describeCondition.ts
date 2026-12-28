import { formatNumber } from '../format.ts'
import type { Condition, Range } from './rule.ts'

/** The model writes this many days when the brief says "ever" or "never". */
const wholeHistoryDays = 3650

export interface Description {
  label: string
  value: string
}

/** Puts a condition into words that a marketer can compare with the brief. */
export function describeCondition(condition: Condition): Description {
  switch (condition.type) {
    case 'city':
      return { label: 'Şehir', value: condition.cities.join(' veya ') }
    case 'carts':
      return { label: 'Sepete ekleme', value: describeActivity(condition) }
    case 'orders':
      return { label: 'Sipariş', value: describeActivity(condition) }
    case 'total_spent':
      return {
        label: 'Toplam harcama',
        value: `${describePeriod(condition.within_days)} ${describeRange(condition.amount_try, 'TL')}`,
      }
    case 'membership':
      return { label: 'Üyelik süresi', value: describeRange(condition.days, 'gün') }
  }
}

function describeActivity(activity: { count: Range; within_days: number; category?: string }): string {
  const count = activity.count.max === 0 ? 'hiç' : describeRange(activity.count, 'kez')
  const category = activity.category ? ` (${activity.category})` : ''
  return `${describePeriod(activity.within_days)} ${count}${category}`
}

function describePeriod(days: number): string {
  return days >= wholeHistoryDays ? 'bugüne kadar' : `son ${formatNumber(days)} günde`
}

function describeRange({ min, max }: Range, unit: string): string {
  if (min !== undefined && max !== undefined) {
    return min === max
      ? `tam ${formatNumber(min)} ${unit}`
      : `${formatNumber(min)}-${formatNumber(max)} ${unit}`
  }
  if (min !== undefined) {
    return `en az ${formatNumber(min)} ${unit}`
  }
  return `en fazla ${formatNumber(max ?? 0)} ${unit}`
}
