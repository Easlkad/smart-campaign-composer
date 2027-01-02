import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeRule } from './describeRule.ts'
import type { Condition } from './rule.ts'

const city: Condition = { type: 'city', cities: ['İstanbul'] }
const member: Condition = { type: 'membership', days: { min: 30 } }

test('a rule is written with one condition on a line', () => {
  assert.equal(describeRule({ conditions: [city, member] }), 'Şehir: İstanbul\nÜyelik süresi: en az 30 gün')
  assert.equal(describeRule({ conditions: [] }), 'Tüm müşteriler')
  assert.equal(describeRule({ conditions: [city], any_of: [{ conditions: [member] }, { conditions: [city] }] }), 'Şehir: İstanbul\nŞunlardan en az biri:\nÜyelik süresi: en az 30 gün\nveya\nŞehir: İstanbul')
})
