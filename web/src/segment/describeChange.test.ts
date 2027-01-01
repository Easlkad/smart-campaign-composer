import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeChange } from './describeChange.ts'

test('a change is told as a number and as a percentage', () => {
  assert.equal(describeChange(630, 948), '318 kişi arttı (%50,5)')
  assert.equal(describeChange(1000, 250), '750 kişi azaldı (%75)')
  assert.equal(describeChange(630, 0), '630 kişi azaldı (%100)')
  assert.equal(describeChange(1000, 3500), '2.500 kişi arttı (%250)')
})

test('a percentage that would mislead is not shown', () => {
  assert.equal(describeChange(630, 630), 'kişi sayısı değişmedi')
  assert.equal(describeChange(0, 12), '12 kişi arttı')
  assert.equal(describeChange(100_000, 100_001), '1 kişi arttı (%0,1’den az)')
})
