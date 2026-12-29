import assert from 'node:assert/strict'
import { test } from 'node:test'

import { askToStop, describeStatus } from './describeStatus.ts'
import type { ChannelProgress, Progress } from './progress.ts'

const channel: ChannelProgress = { waiting: 0, sent: 0, failed: 0, skipped: 0, unknown: 0, reasons: {} }

function progress(sms: Partial<ChannelProgress>, email: Partial<ChannelProgress>): Progress {
  const all = { sms: { ...channel, ...sms }, email: { ...channel, ...email } }
  return { ...all, finished: all.sms.waiting + all.email.waiting === 0, stopped: false }
}

test('a stopped campaign shows what was really cancelled and sent', () => {
  // One of the skipped messages has nothing to do with the stop.
  const sms = { sent: 1200, skipped: 31, reasons: { campaign_stopped: 30, no_consent: 1 } }
  const email = { sent: 5, skipped: 10, reasons: { campaign_stopped: 10 } }
  const numbers = 'Kampanya durduruldu. 40 mesaj iptal edildi, 1.205 mesaj zaten gönderilmişti.'
  assert.equal(describeStatus(progress(sms, email), true), numbers)
  assert.equal(describeStatus(progress(sms, { ...email, unknown: 2 }), true), `${numbers} 2 mesajın ulaşıp ulaşmadığı belirsiz.`)
})

test('no numbers are promised while messages are still waiting', () => {
  const sending = progress({ waiting: 3, sent: 4 }, { waiting: 2000 })
  assert.equal(describeStatus(sending, true), 'Durduruluyor, bekleyen mesajlar iptal ediliyor…')
  assert.equal(describeStatus(sending, false), 'Gönderiliyor…')
  assert.match(askToStop(sending), /yaklaşık 2\.003 mesaj/)
})
