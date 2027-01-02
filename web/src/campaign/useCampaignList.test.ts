import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope } from 'vue'

import { holdRequests, releaseRequests } from '../api/http.ts'
import type { CampaignSummary } from './summary.ts'
import { useCampaignList } from './useCampaignList.ts'

let requests = 0
let answer: CampaignSummary[] | undefined
const scope = { stop: () => {} }

function summary(waiting: number): CampaignSummary {
  return { id: '1', brief: 'x', created_at: '', created_by: null, approval_requested_at: null, approval_requested_by: null, approved_at: '2026-01-01', scheduled_at: null, stopped_at: null, declined: '', started: true, messages: 3, waiting, sent: 3 - waiting }
}

function openList() {
  const effects = effectScope()
  scope.stop = () => effects.stop()
  return effects.run(useCampaignList)!
}

/** Lets the answers of the fake server arrive. */
async function settle() {
  for (let i = 0; i < 10; i++) await Promise.resolve()
}

beforeEach(() => {
  requests = 0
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
  assert.equal(list.campaigns.value?.[0]?.waiting, 0)

  mock.timers.tick(59_999)
  await settle()
  assert.equal(requests, 2)
  mock.timers.tick(1)
  await settle()
  assert.equal(requests, 3)
})

test('a scheduled campaign is asked for rarely, until its start is near', async () => {
  answer = [{ ...summary(3), started: false, scheduled_at: new Date(70_000).toISOString() }]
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
  assert.equal(list.campaigns.value?.length, 1)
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
  assert.equal(list.campaigns.value?.length, 1)
  assert.notEqual(list.error.value, '')

  answer = [summary(1)]
  releaseRequests()
  await settle()
  assert.equal(list.error.value, '')
  assert.equal(list.campaigns.value?.[0]?.waiting, 1)
  mock.timers.tick(5000)
  await settle()
  assert.equal(requests, 3, 'it follows the campaigns again')
})
