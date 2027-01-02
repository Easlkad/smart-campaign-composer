import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope, type EffectScope } from 'vue'

import { holdRequests, releaseRequests } from '../api/http.ts'
import type { ChannelProgress, Progress } from './progress.ts'
import { useProgress } from './useProgress.ts'

/** Stands in for the browser's EventSource. */
class FakeSource extends EventTarget {
  static CLOSED = 2
  static all: FakeSource[] = []
  readonly url: string
  readyState = 1
  onerror: (() => void) | undefined

  constructor(url: string) {
    super()
    this.url = url
    FakeSource.all.push(this)
  }

  close() {
    this.readyState = FakeSource.CLOSED
  }

  receive(progress: Progress) {
    this.dispatchEvent(new MessageEvent('progress', { data: JSON.stringify(progress) }))
  }

  fail(readyState: number) {
    this.readyState = readyState
    this.onerror?.()
  }
}

function progress(sent: number, finished = false): Progress {
  const channel: ChannelProgress = { preparing: 0, waiting: 0, sent, failed: 0, skipped: 0, unknown: 0, reasons: {} }
  return { started: true, sms: channel, email: channel, variants: null, stopped_at: null, stopped_by: null, finished_at: null, finished, stopped: false }
}

const page = Object.assign(new EventTarget(), { hidden: false })
let scope: EffectScope
let signedOut = false

/** Lets the answer about the session arrive. */
async function settle() {
  for (let i = 0; i < 10; i++) await Promise.resolve()
}

function show(visible: boolean) {
  page.hidden = !visible
  page.dispatchEvent(new Event('visibilitychange'))
}

function openConnections(): number {
  return FakeSource.all.filter((source) => source.readyState !== FakeSource.CLOSED).length
}

beforeEach(() => {
  FakeSource.all = []
  signedOut = false
  mock.method(globalThis, 'fetch', async () =>
    signedOut ? { ok: false, json: async () => ({ code: 'not_signed_in' }) } : Response.json({ user: {}, expires_at: '' }),
  )
  page.hidden = false
  Object.assign(globalThis, { EventSource: FakeSource, document: page })
  mock.timers.enable({ apis: ['setTimeout'] })
  scope = effectScope()
})

afterEach(() => {
  scope.stop()
  mock.timers.reset()
  mock.restoreAll()
})

test('shows the latest numbers and stops at the end', () => {
  const panel = scope.run(() => useProgress('7'))!
  const [source] = FakeSource.all
  assert.equal(source!.url, '/api/campaigns/7/progress')

  source!.receive(progress(5))
  assert.equal(panel.progress.value?.sms.sent, 5)
  source!.receive(progress(9, true))
  assert.equal(panel.progress.value?.sms.sent, 9)
  assert.equal(openConnections(), 0)

  show(false)
  show(true)
  assert.equal(FakeSource.all.length, 1)
})

test('connects again after an error', async () => {
  const panel = scope.run(() => useProgress('7'))!
  mock.method(Math, 'random', () => 0)
  FakeSource.all[0]!.fail(0)
  assert.equal(openConnections(), 0, 'the browser must not reconnect at its own pace')
  await settle()
  assert.equal(panel.connectionLost.value, true)
  mock.timers.tick(1500)
  assert.equal(FakeSource.all.length, 2)

  mock.method(Math, 'random', () => 0.99)
  FakeSource.all[1]!.fail(FakeSource.CLOSED)
  await settle()
  mock.timers.tick(4400)
  assert.equal(FakeSource.all.length, 2)
  mock.timers.tick(100)
  assert.equal(FakeSource.all.length, 3)
  FakeSource.all[2]!.receive(progress(1))
  assert.equal(panel.connectionLost.value, false)
})

test('after the session has ended it waits until somebody has signed in', async () => {
  const panel = scope.run(() => useProgress('7'))!
  signedOut = true
  FakeSource.all[0]!.fail(FakeSource.CLOSED)
  holdRequests()
  await settle()
  mock.timers.tick(60_000)
  assert.equal(panel.connectionLost.value, false)
  assert.equal(FakeSource.all.length, 1)

  signedOut = false
  releaseRequests()
  assert.equal(openConnections(), 1)

  scope.stop()
  holdRequests()
  releaseRequests()
  assert.equal(openConnections(), 0)
})

test('only a refused connection is a reason to ask for the session', async () => {
  scope.run(() => useProgress('7'))
  const asked = (globalThis.fetch as unknown as { mock: { callCount(): number } }).mock
  FakeSource.all[0]!.fail(0)
  await settle()
  assert.equal(asked.callCount(), 0)
  mock.timers.tick(4500)
  FakeSource.all[1]!.fail(FakeSource.CLOSED)
  await settle()
  assert.equal(asked.callCount(), 1)
})

test('hidden tabs and closed panels hold no connection', async () => {
  scope.run(() => useProgress('7'))
  show(false)
  assert.equal(openConnections(), 0)
  show(true)
  assert.equal(openConnections(), 1)

  FakeSource.all[1]!.fail(FakeSource.CLOSED)
  scope.stop()
  await settle()
  mock.timers.tick(10_000)
  show(true)
  assert.equal(openConnections(), 0)
})
