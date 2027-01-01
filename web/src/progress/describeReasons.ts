import { formatNumber } from '../format.ts'

/** The reasons of backend/internal/delivery/policy.go, for people. */
const explanations: Record<string, string> = {
  no_consent: 'onaydan sonra iznini geri çekti',
  campaign_stopped: 'kampanya durdurulduğu için gönderilmedi',
  customer_deleted: 'müşteri kaydı silindiği için gönderilmedi',
  left_segment: 'artık hedef kitlede değil',
  not_prepared: 'mesajı teknik bir hata nedeniyle hazırlanamadığı için gönderilmedi',
  rejected: 'sağlayıcı tarafından reddedildi',
  too_many_attempts: 'bütün denemelerde hata aldı',
  retried_too_long: 'denemeler çok uzun sürdüğü için gönderilemedi',
  unfit_content: 'kişiye özel metni sınırı aştığı için gönderilmedi',
  untrusted_link: 'metninde artık izin verilmeyen bir link olduğu için gönderilmedi',
  no_answer: 'için sağlayıcı cevap vermedi, ulaşıp ulaşmadığı belirsiz',
  worker_lost: 'gönderilirken sistem kesildi, ulaşıp ulaşmadığı belirsiz',
}

/** Explains the messages that were not sent, the most frequent reason first. */
export function describeReasons(reasons: Record<string, number>): string[] {
  return Object.entries(reasons)
    .sort(([, a], [, b]) => b - a)
    .map(([reason, count]) => `${formatNumber(count)} kişi: ${explanations[reason] ?? 'bilinmeyen bir nedenle gönderilmedi'}`)
}
