import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeReasons } from './describeReasons.ts'

test('the most frequent reason comes first', () => {
  assert.deepEqual(describeReasons({ left_segment: 5, no_consent: 1200 }), [
    '1.200 kişi: onaydan sonra iznini geri çekti',
    '5 kişi: artık hedef kitlede değil',
  ])
})

test('an unknown reason is not hidden', () => {
  assert.deepEqual(describeReasons({ something_new: 1 }), ['1 kişi: bilinmeyen bir nedenle gönderilmedi'])
})
