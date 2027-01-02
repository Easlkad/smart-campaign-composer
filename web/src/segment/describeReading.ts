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

/** Says whom a reading leaves out. Each one selects everybody that the one before it does, so the last is the widest. */
export function describeLeftOut(reading: Reading, readings: Reading[]): string {
  const leftOut = (readings.at(-1)?.total ?? reading.total) - reading.total
  return leftOut > 0 ? `en geniş seçeneğe göre ${formatNumber(leftOut)} kişi dışarıda kalır` : ''
}

function describeAll(conditions: Condition[]): string {
  return conditions.map(describeCondition).map(({ label, value }) => `${label}: ${value}`).join(' ve ')
}
