import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeChannel } from './describeChannel.ts'
import type { ChannelProgress } from './progress.ts'

const channel: ChannelProgress = {
  preparing: 0,
  waiting: 0,
  sent: 376,
  failed: 2,
  skipped: 1290,
  unknown: 1,
  reasons: { campaign_stopped: 1283, no_consent: 7, rejected: 2, no_answer: 1 },
}

function read(channel: ChannelProgress, stopped: boolean) {
  const { numbers, ...rest } = describeChannel(channel, stopped)
  return { ...rest, numbers: Object.fromEntries(numbers.map(({ label, value }) => [label, value])) }
}

test('a stopped campaign shows what was sent and tells cancelled from skipped', () => {
  const { summary, reached, all, numbers } = read(channel, true)
  assert.equal(summary, '376 / 1.669 gönderildi')
  assert.deepEqual([reached, all], [376, 1669])
  assert.deepEqual(numbers, { Gönderildi: 376, 'İptal edildi': 1283, Başarısız: 2, Atlandı: 7, Belirsiz: 1 })
})

test('the numbers of a stopped campaign add up', () => {
  const { all, numbers } = read({ ...channel, waiting: 40 }, true)
  assert.equal(numbers.Bekliyor, 40)
  assert.equal(Object.values(numbers).reduce((sum, value) => sum + value), all)
})

test('the cancelled messages are not explained twice', () => {
  assert.ok(!read(channel, true).reasons.some((reason) => reason.includes('durdurulduğu')))
  assert.equal(read(channel, true).reasons.length, 3)
})

test('a running campaign shows what is done', () => {
  const { summary, numbers } = read({ ...channel, waiting: 100, skipped: 7, reasons: { no_consent: 7 } }, false)
  assert.equal(summary, '386 / 486 tamamlandı')
  assert.deepEqual(numbers, { Gönderildi: 376, Bekliyor: 100, Başarısız: 2, Atlandı: 7, Belirsiz: 1 })
})
