import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope, nextTick, ref } from 'vue'

import type { HistoryEvent, HistoryPage } from './history.ts'
import { useHistory } from './useHistory.ts'

const grouped = ref(true)
const version = ref(1)
let answers: (HistoryPage | undefined)[] = []
let requests: string[] = []
let close = () => {}

/** Events with these numbers, each of them a group of its own. */
function page(numbers: number[], next_cursor: string | null = null): HistoryPage {
  return { events: numbers.map((number) => line(number)), next_cursor }
}

function line(number: number, group_start = number): HistoryEvent {
  return { number, group_start, kind: 'edited', version: number, previous_version: null, saves: 1, began_at: '', at: '', by: null, changes: null, details: {} }
}

function open() {
  const scope = effectScope()
  close = () => scope.stop()
  return scope.run(() => useHistory('7', () => grouped.value, () => version.value))!
}

async function settle() {
  await nextTick()
  for (let i = 0; i < 10; i++) await Promise.resolve()
}

beforeEach(() => {
  grouped.value = true
  version.value = 1
  requests = []
  mock.method(globalThis, 'fetch', async (path: string) => {
    requests.push(path.replace('/api/campaigns/7/history?', ''))
    const answer = answers.shift()
    if (answer === undefined) throw new TypeError('offline')
    return Response.json(answer)
  })
})

afterEach(() => {
  close()
  mock.restoreAll()
})

async function settleFully() {
  await settle()
  await new Promise((resolve) => setImmediate(resolve))
}

test('older lines are added below, and stay when the campaign changes', async () => {
  answers = [page([5, 4], 'NA'), page([3, 2, 1]), { events: [line(6, 5), line(4)], next_cursor: 'NA' }]
  const history = open()
  await settleFully()
  await history.loadOlder()
  version.value++
  await settleFully()

  assert.deepEqual(requests, ['grouped=true', 'grouped=true&cursor=NA', 'grouped=true'])
  assert.deepEqual(history.shown.value?.events.map(({ number }) => number), [6, 4, 3, 2, 1])
  assert.equal(history.shown.value?.next_cursor, null)
})

test('older lines are dropped when something between them is missing', async () => {
  answers = [page([2, 1]), page([9, 8], 'OA')]
  const history = open()
  await settleFully()
  version.value++
  await settleFully()
  assert.deepEqual(history.shown.value?.events.map(({ number }) => number), [9, 8])
  assert.equal(history.shown.value?.next_cursor, 'OA')
})

test('a failure keeps the lines, and what has failed is repeated', async () => {
  answers = [page([5, 4], 'NA'), undefined, page([3])]
  const history = open()
  await settleFully()
  await history.loadOlder()
  assert.notEqual(history.error.value, '')
  assert.equal(history.shown.value?.events.length, 2)
  await history.retry()
  assert.equal(history.error.value, '')
  assert.deepEqual(history.shown.value?.events.map(({ number }) => number), [5, 4, 3])
})

test('grouped lines do not stand below an error about single ones', async () => {
  answers = [page([5]), undefined]
  const history = open()
  await settleFully()
  grouped.value = false
  await settleFully()
  assert.equal(requests[1], 'grouped=false')
  assert.equal(history.shown.value, undefined)
})
