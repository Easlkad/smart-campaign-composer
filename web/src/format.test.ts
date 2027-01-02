import assert from 'node:assert/strict'
import { test } from 'node:test'

import { formatDuration } from './format.ts'

test('a duration leaves out what is zero', () => {
  assert.deepEqual([252, 60, 9, 0].map(formatDuration), ['4 dakika 12 saniye', '1 dakika', '9 saniye', '0 saniye'])
})
