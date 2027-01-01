import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Rule } from './rule.ts'
import { addAlternative, countConditions, findProblem, isValid, newCondition, removeGroup, toForm, toRule } from './ruleForm.ts'

test('a rule survives the form unchanged', () => {
  const rule: Rule = {
    conditions: [
      { type: 'city', cities: ['İstanbul', 'Ankara'] },
      { type: 'carts', count: { min: 1 }, within_days: 30 },
      { type: 'orders', count: { max: 0 }, within_days: 3650 },
      { type: 'orders', count: { min: 3, max: 3 }, within_days: 90, category: 'Ayakkabı' },
      { type: 'total_spent', amount_try: { max: 0 }, within_days: 7 },
      { type: 'membership', days: { min: 30, max: 60 } },
    ],
  }
  const form = toForm(rule)
  assert.deepEqual(toRule(form), rule)
  assert.deepEqual(form.conditions.map(findProblem), rule.conditions.map(() => undefined))
})

const ankara = { type: 'city' as const, cities: ['Ankara'] }
const member = { type: 'membership' as const, days: { max: 7 } }
const buyer = { type: 'orders' as const, count: { min: 1 }, within_days: 30 }

test('groups survive the form unchanged', () => {
  const rule: Rule = { conditions: [ankara], any_of: [{ conditions: [member] }, { conditions: [buyer, member] }] }
  const form = toForm(rule)
  assert.deepEqual(toRule(form), rule)
  assert.equal(countConditions(form), 4)
  assert.ok(isValid(form))
})

test('the first alternative turns the rule into one side of an "or"', () => {
  const form = addAlternative(toForm({ conditions: [ankara, buyer] }))
  assert.deepEqual(toRule(form), { conditions: [], any_of: [{ conditions: [ankara, buyer] }, { conditions: [] }] })
  assert.equal(isValid(form), false, 'everybody would meet an empty side')
  assert.equal(addAlternative(form).groups.length, 3)
})

test('the last side applies to everybody', () => {
  const form = toForm({ conditions: [ankara], any_of: [{ conditions: [member] }, { conditions: [buyer] }, { conditions: [buyer, member] }] })
  const two = removeGroup(form, form.groups[2]!.id)
  assert.deepEqual(toRule(two), { conditions: [ankara], any_of: [{ conditions: [member] }, { conditions: [buyer] }] })
  assert.deepEqual(toRule(removeGroup(two, two.groups[0]!.id)), { conditions: [ankara, buyer] })
})

test('a mistake in a group is found', () => {
  const form = toForm({ conditions: [], any_of: [{ conditions: [member] }, { conditions: [buyer] }] })
  form.groups[1]!.conditions[0]!.withinDays = ''
  assert.equal(isValid(form), false)
})

test('a bound that is hidden has no effect', () => {
  const form = { ...newCondition('orders'), min: 5, max: 2 }
  assert.deepEqual(toRule({ conditions: [{ ...form, comparison: 'at_most' }], groups: [] }).conditions[0], { type: 'orders', count: { max: 2 }, within_days: 30 })
  assert.deepEqual(toRule({ conditions: [{ ...form, comparison: 'none' }], groups: [] }).conditions[0], { type: 'orders', count: { max: 0 }, within_days: 30 })
})

test('mistakes are explained', () => {
  const orders = newCondition('orders')
  assert.match(findProblem(newCondition('city')) ?? '', /şehir/)
  assert.match(findProblem({ ...orders, min: '' }) ?? '', /Değer/)
  assert.match(findProblem({ ...orders, min: 1.5 }) ?? '', /tam sayı/)
  assert.match(findProblem({ ...orders, min: 1001 }) ?? '', /1\.000/)
  assert.match(findProblem({ ...orders, comparison: 'between', min: 5, max: '' }) ?? '', /Değer/)
  assert.match(findProblem({ ...orders, comparison: 'between', min: 5, max: 2 }) ?? '', /Alt sınır/)
  assert.match(findProblem({ ...orders, withinDays: 0 }) ?? '', /Gün/)
  assert.equal(findProblem(orders), undefined)
})
