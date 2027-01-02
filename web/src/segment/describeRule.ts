import { describeCondition } from './describeCondition.ts'
import { groupsOf, selectsEveryone, type Condition, type Rule } from './rule.ts'

/** Puts a whole rule into words, with one condition on a line. */
export function describeRule(rule: Rule): string {
  if (selectsEveryone(rule)) return 'Tüm müşteriler'
  const groups = groupsOf(rule).map(({ conditions }) => describeAll(conditions))
  return [
    ...(rule.conditions.length > 0 ? [describeAll(rule.conditions)] : []),
    ...(groups.length > 0 ? ['Şunlardan en az biri:', groups.join('\nveya\n')] : []),
  ].join('\n')
}

function describeAll(conditions: Condition[]): string {
  return conditions
    .map((condition) => {
      const { label, value } = describeCondition(condition)
      return `${label}: ${value}`
    })
    .join('\n')
}
