import assert from 'node:assert/strict'
import { test } from 'node:test'

import { formatDuration, formatMoments } from './format.ts'

test('a duration leaves out what is zero', () => {
  assert.deepEqual([252, 60, 9, 0].map(formatDuration), ['4 dakika 12 saniye', '1 dakika', '9 saniye', '0 saniye'])
})

test('a span of time repeats only what is different', () => {
  const now = new Date('2027-01-05T10:00:00Z')
  assert.equal(formatMoments('2027-01-02T10:00:00Z', '2027-01-02T10:12:00Z', now), '2 Oca 13:00–13:12')
  assert.equal(formatMoments('2027-01-02T10:00:00Z', '2027-01-02T10:00:40Z', now), '2 Oca 13:00')
  assert.match(formatMoments('2026-12-31T20:55:00Z', '2026-12-31T21:03:00Z', now), /2026.*2027/)
})
