import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope, nextTick, ref } from 'vue'

import { holdRequests, releaseRequests } from '../api/http.ts'
import type { CampaignSummary } from './summary.ts'
import { useCampaignList } from './useCampaignList.ts'

let requests = 0
let pagesLost = 0
const query = ref<string>()
let answer: CampaignSummary[] | undefined
const scope = { stop: () => {} }

function summary(waiting: number): CampaignSummary {
  return { id: '1', state: waiting > 0 ? 'sending' : 'finished', brief: 'x', created_at: '', created_by: null, approval_requested_at: null, approval_requested_by: null, approved_at: '2026-01-01', scheduled_at: null, stopped_at: null, declined: '', started: true, messages: 3, waiting, sent: 3 - waiting }
}

function openList() {
  const effects = effectScope()
  scope.stop = () => effects.stop()
  return effects.run(() => useCampaignList(() => query.value, () => pagesLost++))!
}

/** Lets the answers of the fake server arrive. */
async function settle() {
  for (let i = 0; i < 10; i++) await Promise.resolve()
}

beforeEach(() => {
  requests = 0
  pagesLost = 0
  query.value = undefined
  mock.timers.enable({ apis: ['setTimeout', 'Date'] })
  Object.assign(globalThis, { document: { hidden: false } })
  mock.method(globalThis, 'fetch', async () => {
    requests++
    if (answer === undefined) throw new TypeError('offline')
    return { ok: true, json: async () => ({ campaigns: answer }) }
  })
})

afterEach(() => {
  scope.stop()
  mock.timers.reset()
  mock.restoreAll()
})

test('the list follows a campaign until it is sent, and then looks for news rarely', async () => {
  answer = [summary(2)]
  const list = openList()
  await settle()
  answer = [summary(0)]
  mock.timers.tick(5000)
  await settle()
  assert.equal(list.shown.value?.campaigns[0]?.waiting, 0)

  mock.timers.tick(59_999)
  await settle()
  assert.equal(requests, 2)
  mock.timers.tick(1)
  await settle()
  assert.equal(requests, 3)
})

test('a scheduled campaign is asked for rarely, until its start is near', async () => {
  answer = [{ ...summary(3), state: 'scheduled', started: false, scheduled_at: new Date(70_000).toISOString() }]
  openList()
  await settle()
  mock.timers.tick(59_999)
  await settle()
  assert.equal(requests, 1)
  mock.timers.tick(1)
  await settle()
  assert.equal(requests, 2)
  mock.timers.tick(10_000)
  await settle()
  assert.equal(requests, 3)
})

test('a failure keeps the old list and goes on', async () => {
  answer = [summary(2)]
  const list = openList()
  await settle()
  answer = undefined
  mock.timers.tick(5000)
  await settle()
  assert.equal(list.shown.value?.campaigns.length, 1)
  assert.notEqual(list.error.value, '')

  answer = [summary(1)]
  mock.timers.tick(5000)
  await settle()
  assert.equal(list.error.value, '')
})

test('a hidden tab and a closed list ask for nothing', async () => {
  answer = [summary(2)]
  openList()
  await settle()
  Object.assign(globalThis, { document: { hidden: true } })
  mock.timers.tick(20_000)
  await settle()
  assert.equal(requests, 1)

  Object.assign(globalThis, { document: { hidden: false } })
  scope.stop()
  mock.timers.tick(20_000)
  await settle()
  assert.equal(requests, 1)
})

test('without a session the list waits until somebody has signed in', async () => {
  answer = [summary(2)]
  const list = openList()
  await settle()
  holdRequests()
  mock.timers.tick(60_000)
  await settle()
  assert.equal(requests, 1)
  assert.equal(list.shown.value?.campaigns.length, 1)
  assert.notEqual(list.error.value, '')

  answer = [summary(1)]
  releaseRequests()
  await settle()
  assert.equal(list.error.value, '')
  assert.equal(list.shown.value?.campaigns[0]?.waiting, 1)
  mock.timers.tick(5000)
  await settle()
  assert.equal(requests, 3, 'it follows the campaigns again')
})

/** Answers by hand, in any order. Like the real one, it fails as soon as it is aborted. */
function serveByHand() {
  const waiting = new Map<string, { resolve: (body: unknown) => void; fail: (status: number, body: unknown) => void; signal: AbortSignal }>()
  mock.method(globalThis, 'fetch', (path: string, { signal }: { signal: AbortSignal }) => new Promise((resolve, reject) => {
    requests++
    signal.addEventListener('abort', () => reject(new DOMException('', 'AbortError')))
    waiting.set(path.replace('/api/campaigns', ''), {
      signal,
      resolve: (body) => resolve({ ok: true, json: async () => body }),
      fail: (status, body) => resolve({ ok: false, status, json: async () => body }),
    })
  }))
  return waiting
}

function pageOf(id: string, total = 1) {
  return { campaigns: [{ ...summary(0), id }], total, total_is_minimum: false, previous_cursor: null, next_cursor: null }
}

test('only the last of several quick changes counts', async () => {
  const waiting = serveByHand()
  query.value = 'q=a'
  const list = openList()
  query.value = 'q=ab'
  await nextTick()
  query.value = 'q=abc'
  await nextTick()
  assert.deepEqual([...waiting.values()].map(({ signal }) => signal.aborted), [true, true, false])

  waiting.get('/search?q=abc')!.resolve(pageOf('abc'))
  await settle()
  waiting.get('/search?q=a')!.resolve(pageOf('a'))
  waiting.get('/search?q=ab')!.resolve(pageOf('ab'))
  await settle()
  assert.equal(list.shown.value?.campaigns[0]?.id, 'abc')
  assert.equal(list.loading.value, false)
  assert.equal(list.error.value, '')
})

test('the old campaigns stay until the new ones are there, but not below an error', async () => {
  const waiting = serveByHand()
  query.value = 'q=a'
  const list = openList()
  waiting.get('/search?q=a')!.resolve(pageOf('a'))
  await settle()

  query.value = 'q=b'
  await nextTick()
  assert.equal(list.shown.value?.query, 'q=a')
  assert.equal(list.loading.value, true)
  waiting.get('/search?q=b')!.fail(500, { code: 'internal' })
  await settle()
  assert.equal(list.shown.value === undefined, true)
  assert.notEqual(list.error.value, '')

  void list.retry()
  assert.equal(list.loading.value, true)
  waiting.get('/search?q=b')!.resolve(pageOf('b'))
  await settle()
  assert.equal(list.shown.value?.campaigns[0]?.id, 'b')
  assert.equal(list.error.value, '')
})

test('a refresh is not shown as loading', async () => {
  const waiting = serveByHand()
  query.value = 'q=a'
  const list = openList()
  waiting.get('/search?q=a')!.resolve(pageOf('a'))
  await settle()
  mock.timers.tick(60_000)
  assert.equal(requests, 2)
  assert.equal(list.loading.value, false)
})

test('a page that is gone is reported, and an empty result is not', async () => {
  const waiting = serveByHand()
  query.value = 'q=a&cursor=x'
  openList()
  waiting.get('/search?q=a&cursor=x')!.resolve({ ...pageOf('a', 30), campaigns: [] })
  await settle()
  assert.equal(pagesLost, 1)

  query.value = 'q=a&cursor=broken'
  await nextTick()
  waiting.get('/search?q=a&cursor=broken')!.fail(400, { code: 'invalid_filter', details: ['cursor'] })
  await settle()
  assert.equal(pagesLost, 2)

  query.value = 'q=nothing'
  await nextTick()
  waiting.get('/search?q=nothing')!.resolve({ ...pageOf('a', 0), campaigns: [] })
  await settle()
  assert.equal(pagesLost, 2)
})
