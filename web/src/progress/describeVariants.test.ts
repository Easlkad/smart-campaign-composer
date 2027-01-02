import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeVariants } from './describeVariants.ts'
import type { ChannelProgress, Progress } from './progress.ts'

const counts = { a: { people: 1200, sms: 900, email: 1000 }, b: { people: 1100, sms: 800, email: 950 } }

function channel(sent: number, waiting: number): ChannelProgress {
  return { preparing: 0, waiting, sent, failed: 0, skipped: 1, unknown: 0, reasons: {} }
}

const all = channel(0, 0)
const running: Progress = {
  started: true, finished: false, stopped: false, stopped_at: null, stopped_by: null, finished_at: null, sms: all, email: all,
  variants: { a: { sms: channel(1100, 99), email: channel(0, 9) }, b: { sms: channel(5, 0), email: channel(6, 0) } },
}

test('each text has its people and its sent messages', () => {
  assert.deepEqual(describeVariants(running, counts), [
    { variant: 'a', people: '1.200', sms: '1.100 / 1.200', email: '0 / 10' },
    { variant: 'b', people: '1.100', sms: '5 / 6', email: '6 / 7' },
  ])
})

test('a scheduled test has sent nothing yet', () => {
  const [a] = describeVariants({ ...running, started: false, variants: null }, counts)
  assert.deepEqual(a, { variant: 'a', people: '1.200', sms: '0 / 900', email: '0 / 1.000' })
})

test('unknown numbers are not shown as zero', () => {
  assert.deepEqual(describeVariants(undefined, undefined)[1], { variant: 'b', people: '…', sms: '…', email: '…' })
})
