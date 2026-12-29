import assert from 'node:assert/strict'
import { test } from 'node:test'

import { findObstacle } from './obstacle.ts'
import type { Condition, Gap } from './rule.ts'

const city: Condition = { type: 'city', cities: ['Ankara'] }

const gap: Gap = { quote: 'kadın', reason: 'not_selectable', replaced_by: null, effect: 'wider' }

function proposal(conditions: Condition[], unsupported: Gap[], total: number) {
  return { rule: { conditions }, unsupported, audience: { total, sms: total, email: total } }
}

test('a segment that was understood may continue', () => {
  assert.equal(findObstacle(proposal([city], [], 5)), undefined)
  assert.equal(findObstacle(proposal([city], [gap], 5)), undefined)
  assert.equal(findObstacle(proposal([], [], 5000)), undefined)
})

test('everyone is never selected by accident', () => {
  assert.match(findObstacle(proposal([], [gap], 5000)) ?? '', /anlaşılamadı/)
})

test('an empty audience needs no message', () => {
  assert.match(findObstacle(proposal([city], [], 0)) ?? '', /kimse yok/)
})
