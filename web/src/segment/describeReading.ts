import { describeCondition } from './describeCondition.ts'
import { groupsOf, type Condition, type Rule } from './rule.ts'

/** Puts a rule with an "or" into one sentence. */
export function describeReading(rule: Rule): string {
  const groups = groupsOf(rule).map(({ conditions }) => `[${describeAll(conditions)}]`).join(' veya ')
  return rule.conditions.length === 0
    ? `Şunlardan herhangi birine uyanlar: ${groups}.`
    : `[${describeAll(rule.conditions)}] koşuluna mutlaka uyanlardan, ayrıca şunlardan en az birine uyanlar: ${groups}.`
}

function describeAll(conditions: Condition[]): string {
  return conditions.map(describeCondition).map(({ label, value }) => `${label}: ${value}`).join(' ve ')
}
