import type { Campaign } from '../campaign/campaign.ts'
import { formatDateTime, formatNumber } from '../format.ts'
import { countOpen, type Progress } from './progress.ts'

export function describeStatus(campaign: Campaign, progress: Progress | undefined, stopped: boolean): string {
  if (!progress) {
    return 'Durum yükleniyor…'
  }
  if (!progress.started) {
    return stopped ? describeCancellation(progress) : `Zamanlandı: ${formatDateTime(campaign.scheduled_at!)} (Türkiye saati)`
  }
  if (!stopped) {
    return progress.finished ? 'Gönderim tamamlandı.' : describeSending(progress)
  }
  return progress.finished ? describeStop(progress) : 'Durduruluyor, bekleyen mesajlar iptal ediliyor…'
}

/** The first messages leave while the others are still being written. */
function describeSending({ sms, email }: Progress): string {
  return sms.preparing + email.preparing > 0 ? 'Gönderiliyor, kalan mesajlar hazırlanıyor…' : 'Gönderiliyor…'
}

function describeCancellation(progress: Progress): string {
  return progress.finished
    ? `Kampanya başlamadan iptal edildi. ${formatNumber(countCancelled(progress))} mesajın hiçbiri gönderilmedi.`
    : 'İptal ediliyor…'
}

function countCancelled({ sms, email }: Progress): number {
  return (sms.reasons.campaign_stopped ?? 0) + (email.reasons.campaign_stopped ?? 0)
}

/** These numbers are final, unlike the estimate that was shown before the stop. */
function describeStop(progress: Progress): string {
  const { sms, email } = progress
  const unknown = sms.unknown + email.unknown
  const sentences = [
    'Kampanya durduruldu.',
    `${formatNumber(countCancelled(progress))} mesaj iptal edildi, ${formatNumber(sms.sent + email.sent)} mesaj zaten gönderilmişti.`,
  ]
  if (unknown > 0) {
    sentences.push(`${formatNumber(unknown)} mesajın ulaşıp ulaşmadığı belirsiz.`)
  }
  return sentences.join(' ')
}

export function askToStop(campaign: Campaign, { started, sms, email }: Progress): string {
  if (!started) {
    const { messages } = campaign
    return [
      'Zamanlanmış kampanya iptal edilsin mi? Bu işlem geri alınamaz.',
      `${formatNumber(messages.sms + messages.email)} mesaj planlandı. ${formatDateTime(campaign.scheduled_at!)} saatinden önce iptal ederseniz hiçbiri gönderilmez.`,
    ].join('\n\n')
  }
  return [
    'Kampanya durdurulsun mu? Bu işlem geri alınamaz.',
    `Şu anda yaklaşık ${formatNumber(countOpen(sms) + countOpen(email))} mesaj bekliyor. Siz karar verirken gönderim sürer, kesin sayı durdurduktan sonra gösterilir.`,
    'Gönderilmiş mesajlar geri çekilemez.',
  ].join('\n\n')
}
