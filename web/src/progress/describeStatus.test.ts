import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Campaign } from '../campaign/campaign.ts'
import { askToStop, describeStatus } from './describeStatus.ts'
import type { ChannelProgress, Progress } from './progress.ts'

const campaign: Campaign = {
  id: '1', brief: 'x', language: 'tr', unsupported: [], rule: { conditions: [] }, texts: [], angle_b: '',
  version: 1, approved_at: '2027-01-01T00:00:00Z', scheduled_at: '2027-01-02T07:00:00Z', stopped_at: null, declined: '',
  gaps_accepted: false, fallbacks_accepted: [], messages: { sms: 1000, email: 500 },
}

const channel: ChannelProgress = { waiting: 0, sent: 0, failed: 0, skipped: 0, unknown: 0, reasons: {} }

function progress(sms: Partial<ChannelProgress>, email: Partial<ChannelProgress>): Progress {
  const all = { sms: { ...channel, ...sms }, email: { ...channel, ...email } }
  return { started: true, ...all, variants: null, finished: all.sms.waiting + all.email.waiting === 0, stopped: false }
}

test('a stopped campaign shows what was really cancelled and sent', () => {
  // One of the skipped messages has nothing to do with the stop.
  const sms = { sent: 1200, skipped: 31, reasons: { campaign_stopped: 30, no_consent: 1 } }
  const email = { sent: 5, skipped: 10, reasons: { campaign_stopped: 10 } }
  const numbers = 'Kampanya durduruldu. 40 mesaj iptal edildi, 1.205 mesaj zaten gönderilmişti.'
  assert.equal(describeStatus(campaign, progress(sms, email), true), numbers)
  assert.equal(describeStatus(campaign, progress(sms, { ...email, unknown: 2 }), true), `${numbers} 2 mesajın ulaşıp ulaşmadığı belirsiz.`)
})

test('no numbers are promised while messages are still waiting', () => {
  const sending = progress({ waiting: 3, sent: 4 }, { waiting: 2000 })
  assert.equal(describeStatus(campaign, sending, true), 'Durduruluyor, bekleyen mesajlar iptal ediliyor…')
  assert.equal(describeStatus(campaign, sending, false), 'Gönderiliyor…')
  assert.match(askToStop(campaign, sending), /yaklaşık 2\.003 mesaj/)
})

test('before the start a campaign is scheduled or cancelled, never sending', () => {
  const ahead = { ...progress({}, {}), started: false, finished: false }
  assert.equal(describeStatus(campaign, ahead, false), 'Zamanlandı: 2 Oca 2027 10:00 (Türkiye saati)')
  assert.match(askToStop(campaign, ahead), /iptal edilsin mi.*1\.500 mesaj hazır\. 2 Oca 2027 10:00/s)
  assert.equal(describeStatus(campaign, ahead, true), 'İptal ediliyor…')

  const cancelled = { ...progress({ reasons: { campaign_stopped: 1000 } }, { reasons: { campaign_stopped: 500 } }), started: false }
  assert.equal(describeStatus(campaign, cancelled, true), 'Kampanya başlamadan iptal edildi. 1.500 mesajın hiçbiri gönderilmedi.')
})
