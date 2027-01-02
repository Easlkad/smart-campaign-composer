import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeTotal } from './summary.ts'

test('a total that was not counted to the end says so', () => {
  assert.equal(describeTotal({ total: 1000, total_is_minimum: false }), '1.000 kampanya')
  assert.equal(describeTotal({ total: 1000, total_is_minimum: true }), '1.000+ kampanya')
})
