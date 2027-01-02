import { describeCondition } from './describeCondition.ts'
import { formatNumber } from '../format.ts'
import { groupsOf, type Condition, type Reading, type Rule } from './rule.ts'

/** Puts a rule with an "or" into one sentence. */
export function describeReading(rule: Rule): string {
  const groups = groupsOf(rule).map(({ conditions }) => `[${describeAll(conditions)}]`).join(' veya ')
  return rule.conditions.length === 0
    ? `Şunlardan herhangi birine uyanlar: ${groups}.`
    : `[${describeAll(rule.conditions)}] koşuluna mutlaka uyanlardan, ayrıca şunlardan en az birine uyanlar: ${groups}.`
}

/** Says how many people another reading would add or remove. Who they are may differ even at the same number. */
export function compareTotals(reading: Reading, current: Reading): string {
  const difference = reading.total - current.total
  if (difference === 0) return 'şu ankiyle aynı sayıda kişi'
  return `şu ankinden ${formatNumber(Math.abs(difference))} kişi ${difference > 0 ? 'fazla' : 'az'}`
}

function describeAll(conditions: Condition[]): string {
  return conditions.map(describeCondition).map(({ label, value }) => `${label}: ${value}`).join(' ve ')
}
