import { formatNumber } from '../format.ts'
import type { Progress } from './progress.ts'

export function describeStatus(progress: Progress | undefined, stopped: boolean): string {
  if (!progress) {
    return 'Durum yükleniyor…'
  }
  if (!stopped) {
    return progress.finished ? 'Gönderim tamamlandı.' : 'Gönderiliyor…'
  }
  return progress.finished ? describeStop(progress) : 'Durduruluyor, bekleyen mesajlar iptal ediliyor…'
}

/** These numbers are final, unlike the estimate that was shown before the stop. */
function describeStop({ sms, email }: Progress): string {
  const cancelled = (sms.reasons.campaign_stopped ?? 0) + (email.reasons.campaign_stopped ?? 0)
  const unknown = sms.unknown + email.unknown
  const sentences = [
    'Kampanya durduruldu.',
    `${formatNumber(cancelled)} mesaj iptal edildi, ${formatNumber(sms.sent + email.sent)} mesaj zaten gönderilmişti.`,
  ]
  if (unknown > 0) {
    sentences.push(`${formatNumber(unknown)} mesajın ulaşıp ulaşmadığı belirsiz.`)
  }
  return sentences.join(' ')
}

export function askToStop({ sms, email }: Progress): string {
  return [
    'Kampanya durdurulsun mu? Bu işlem geri alınamaz.',
    `Şu anda yaklaşık ${formatNumber(sms.waiting + email.waiting)} mesaj bekliyor. Siz karar verirken gönderim sürer, kesin sayı durdurduktan sonra gösterilir.`,
    'Gönderilmiş mesajlar geri çekilemez.',
  ].join('\n\n')
}
