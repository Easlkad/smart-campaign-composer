import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope, ref, type EffectScope } from 'vue'

import { useCampaignFilters } from './useCampaignFilters.ts'

let scope: EffectScope
let steps: string[]
const search = ref('')

beforeEach(() => {
  mock.timers.enable({ apis: ['setTimeout'] })
  scope = effectScope()
  steps = []
  search.value = ''
})
afterEach(() => {
  scope.stop()
  mock.timers.reset()
})

function open() {
  const go = (kind: string) => (next: string) => {
    steps.push(`${kind} ${next}`)
    search.value = next
  }
  return scope.run(() => useCampaignFilters(() => search.value, { push: go('push'), replace: go('replace') }))!
}

test('typing is applied once, after a pause', () => {
  const list = open()
  list.type('ind')
  mock.timers.tick(299)
  list.type('indirim ')
  mock.timers.tick(299)
  assert.deepEqual(steps, [])
  mock.timers.tick(1)
  assert.deepEqual(steps, ['push q=indirim'])
  assert.equal(list.text.value, 'indirim ', 'a space that is being typed stays')
})

test('a changed text is the same step in the history, and removing it is another one', () => {
  const list = open()
  for (const typed of ['yeni', 'yeni sezon', '']) {
    list.type(typed)
    list.applyText()
  }
  assert.deepEqual(steps, ['push q=yeni', 'replace q=yeni+sezon', 'push '])
  mock.timers.tick(1000)
  assert.equal(steps.length, 3, 'nothing is applied twice')
})

test('another filter takes along what has just been typed', () => {
  const list = open()
  list.type('kargo')
  list.change({ states: ['draft'] })
  mock.timers.tick(1000)
  assert.deepEqual(steps, ['push q=kargo&status=draft'])
})

test('going back shows the text of that address and forgets the typing', () => {
  search.value = 'q=kargo'
  const list = open()
  list.type('kargo bedava')
  search.value = ''
  assert.equal(list.text.value, '')
  mock.timers.tick(1000)
  assert.deepEqual(steps, [])
})

test('everything can be cleared at once', () => {
  search.value = 'q=kargo&status=draft&sort=oldest'
  const list = open()
  assert.equal(list.active.value, true)
  list.clear()
  assert.deepEqual(steps, ['push '])
  assert.equal(list.text.value, '')
  assert.equal(list.active.value, false)
})

test('a closed list applies nothing', () => {
  open().type('kargo')
  scope.stop()
  mock.timers.tick(1000)
  assert.deepEqual(steps, [])
})

test('clearing the filters stays in the plain list, or goes back to the groups', () => {
  search.value = 'status=draft&view=all'
  const list = open()
  list.clear()
  list.change({ states: ['draft'], all: false })
  list.clear()
  assert.deepEqual(steps, ['push view=all', 'push status=draft', 'push '])
})
