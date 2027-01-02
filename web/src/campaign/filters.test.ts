import assert from 'node:assert/strict'
import { test } from 'node:test'

import { noFilters, readFilters, writeFilters, type CampaignFilters } from './filters.ts'

test('filters survive the address', () => {
  const filters: CampaignFilters = {
    text: '%30 indirim & kargo', states: ['draft', 'sending'], creator: 'ayse', createdFrom: '2026-12-01', createdTo: '2026-12-31', order: 'oldest',
  }
  assert.deepEqual(readFilters(writeFilters(filters)), filters)
})

test('without filters the address stays short', () => {
  assert.equal(writeFilters(noFilters), '')
  assert.deepEqual(readFilters(''), noFilters)
})

test('what makes no sense is left out', () => {
  assert.deepEqual(readFilters('q=%20%20&status=lost&created_from=2026-02-31&created_to=yesterday&sort=name&other=1'), noFilters)
  assert.deepEqual(readFilters('created_from=2026-12-31&created_to=2026-12-01'), noFilters)
  assert.deepEqual(readFilters('status=sending&status=draft&status=draft').states, ['draft', 'sending'])
  assert.equal(readFilters(`q=${'a'.repeat(300)}`).text.length, 200)
})
