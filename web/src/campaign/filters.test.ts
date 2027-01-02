import assert from 'node:assert/strict'
import { test } from 'node:test'

import { isFiltered, noFilters, readFilters, readQuery, turnPage, writeFilters, type CampaignFilters } from './filters.ts'

test('filters survive the address', () => {
  const filters: CampaignFilters = {
    text: '%30 indirim & kargo', states: ['draft', 'sending'], creator: 'ayse', createdFrom: '2026-12-01', createdTo: '2026-12-31', order: 'oldest', all: true,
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

test('the api is only asked for a plain list when there is a reason', () => {
  assert.equal(readQuery(''), undefined)
  assert.equal(readQuery('cursor=x&other=1'), undefined)
  assert.equal(readQuery('view=all'), '')
  assert.equal(readQuery('view=all&q=kargo&cursor=x'), 'q=kargo&cursor=x')
  assert.equal(isFiltered(readFilters('view=all')), false)
})

test('another page keeps the filters, and other filters start at the first page', () => {
  const second = turnPage('q=kargo&view=all&cursor=a', 'b')
  assert.equal(second, 'q=kargo&view=all&cursor=b')
  assert.equal(writeFilters(readFilters(second)), 'q=kargo&view=all')
})
