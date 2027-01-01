import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Rule } from './rule.ts'
import { findProblem, newCondition, toForm, toRule } from './ruleForm.ts'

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
  assert.deepEqual(form.map(findProblem), rule.conditions.map(() => undefined))
})

test('groups are not lost when the other conditions are edited', () => {
  const groups = [{ conditions: [{ type: 'membership' as const, days: { max: 7 } }] }, { conditions: [{ type: 'city' as const, cities: ['Ankara'] }] }]
  assert.deepEqual(toRule([], groups), { conditions: [], any_of: groups })
})

test('a bound that is hidden has no effect', () => {
  const form = { ...newCondition('orders'), min: 5, max: 2 }
  assert.deepEqual(toRule([{ ...form, comparison: 'at_most' }]).conditions[0], { type: 'orders', count: { max: 2 }, within_days: 30 })
  assert.deepEqual(toRule([{ ...form, comparison: 'none' }]).conditions[0], { type: 'orders', count: { max: 0 }, within_days: 30 })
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
