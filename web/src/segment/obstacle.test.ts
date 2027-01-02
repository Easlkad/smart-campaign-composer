import assert from 'node:assert/strict'
import { test } from 'node:test'

import { findObstacle } from './obstacle.ts'
import type { Condition, Gap } from './rule.ts'

const city: Condition = { type: 'city', cities: ['Ankara'] }

const gap: Gap = { quote: 'kadın', reason: 'not_selectable', replaced_by: null, effect: 'wider' }

function proposal(conditions: Condition[], unsupported: Gap[], total: number, consents = total) {
  return { language: 'tr', rule: { conditions }, unsupported, languages: ['tr'], audience: { total, sms: consents, email: 0, languages: [] } }
}

test('a segment that was understood may continue', () => {
  assert.equal(findObstacle(proposal([city], [], 5)), undefined)
  assert.equal(findObstacle(proposal([city], [gap], 5)), undefined)
  assert.equal(findObstacle(proposal([], [], 5000)), undefined)
})

test('everyone is never selected by accident', () => {
  assert.match(findObstacle(proposal([], [gap], 5000)) ?? '', /anlaşılamadı/)
  const wish: Gap = { quote: 'İngilizce olsun', reason: 'message_language', replaced_by: null, effect: 'none' }
  assert.equal(findObstacle(proposal([], [wish], 5000)), undefined, 'a wish for a language says nothing about the audience')
})

test('a rule with only groups selects somebody', () => {
  const grouped = { ...proposal([], [gap], 5), rule: { conditions: [], any_of: [{ conditions: [city] }, { conditions: [city] }] } }
  assert.equal(findObstacle(grouped), undefined)
})

test('an empty audience needs no message', () => {
  assert.match(findObstacle(proposal([city], [], 0)) ?? '', /kimse yok/)
  assert.match(findObstacle(proposal([city], [], 5, 0)) ?? '', /izni olan kimse yok/)
})
