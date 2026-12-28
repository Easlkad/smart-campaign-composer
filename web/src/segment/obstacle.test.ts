import assert from 'node:assert/strict'
import { test } from 'node:test'

import { findObstacle } from './obstacle.ts'
import type { Condition } from './rule.ts'

const city: Condition = { type: 'city', cities: ['Ankara'] }

function proposal(conditions: Condition[], unsupported: string[], total: number) {
  return { rule: { conditions }, unsupported, audience: { total, sms: total, email: total } }
}

test('a segment that was understood may continue', () => {
  assert.equal(findObstacle(proposal([city], [], 5)), undefined)
  assert.equal(findObstacle(proposal([city], ['kadın'], 5)), undefined)
  assert.equal(findObstacle(proposal([], [], 5000)), undefined)
})

test('everyone is never selected by accident', () => {
  assert.match(findObstacle(proposal([], ['kadın'], 5000)) ?? '', /anlaşılamadı/)
})

test('an empty audience needs no message', () => {
  assert.match(findObstacle(proposal([city], [], 0)) ?? '', /kimse yok/)
})
