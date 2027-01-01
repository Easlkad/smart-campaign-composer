import assert from 'node:assert/strict'
import { afterEach, mock, test } from 'node:test'
import { effectScope, shallowRef } from 'vue'

import type { Reading, Rule } from './rule.ts'
import { useReadings } from './useReadings.ts'

const izmir = { conditions: [{ type: 'city' as const, cities: ['İzmir'] }] }
const member = { conditions: [{ type: 'membership' as const, days: { min: 731 } }] }
const buyer = { conditions: [{ type: 'orders' as const, count: { min: 3 }, within_days: 90 }] }

const shared: Rule = { conditions: izmir.conditions, any_of: [buyer, member] }
const separate: Rule = { conditions: [], any_of: [izmir, buyer, member] }
const both: Reading[] = [{ rule: shared, total: 110, groups: [110, 10] }, { rule: separate, total: 1111, groups: [1110, 110, 11] }]

afterEach(() => mock.restoreAll())

const settle = () => new Promise((resolve) => setTimeout(resolve))

function setUp(first: Rule | undefined, respond = async () => Response.json({ readings: both })) {
  const fetched = mock.method(globalThis, 'fetch', respond)
  const rule = shallowRef(first)
  const question = effectScope().run(() => useReadings(() => rule.value))!
  const apply = async (chosen: Rule) => {
    rule.value = structuredClone(chosen)
    return true
  }
  return { rule, question, apply, requests: () => fetched.mock.callCount() }
}

test('a rule without "or" is not asked about', async () => {
  const { question, requests } = setUp(izmir)
  await settle()
  assert.equal(question.unanswered.value, false)
  assert.equal(requests(), 0)
})

test('the current reading is accepted without a change', async () => {
  const { question } = setUp(shared)
  assert.equal(question.unanswered.value, true)
  await settle()
  await question.choose(question.readings.value[0]!, () => assert.fail('the rule is already the right one'))
  assert.equal(question.unanswered.value, false)
  assert.equal(question.current.value?.total, 110)
})

test('the other reading changes the rule, and there is a way back', async () => {
  const { rule, question, apply, requests } = setUp(shared)
  await settle()
  await question.choose(question.readings.value[1]!, apply)
  assert.deepEqual(rule.value, separate)
  assert.equal(question.accepted.value, true)
  assert.equal(question.current.value?.total, 1111)

  await question.choose(question.readings.value[0]!, apply)
  assert.deepEqual(rule.value, shared)
  assert.equal(question.accepted.value, true)
  assert.equal(requests(), 1)
})

test('an edited rule is asked about again', async () => {
  const { rule, question, requests } = setUp(shared)
  await settle()
  await question.choose(question.readings.value[0]!, async () => true)
  rule.value = { conditions: [], any_of: [member, buyer] }
  assert.equal(question.unanswered.value, true)
  assert.equal(question.readings.value.length, 0)
  await settle()
  assert.equal(requests(), 2)
})

test('a change that fails accepts nothing', async () => {
  const { question } = setUp(shared)
  await settle()
  await question.choose(question.readings.value[1]!, async () => false)
  assert.equal(question.unanswered.value, true)
})

test('without numbers the question stays open', async () => {
  const { question } = setUp(shared, async () => Response.json({ code: 'internal' }, { status: 500 }))
  await settle()
  assert.equal(question.failed.value, true)
  assert.equal(question.unanswered.value, true)
})
