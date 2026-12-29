import type { SegmentProposal } from '../api/segments.ts'

/** Says why no message should be written for a segment, or nothing. */
export function findObstacle({ rule, unsupported, audience }: SegmentProposal): string | undefined {
  if (rule.conditions.length === 0 && unsupported.length > 0) {
    return 'Hedef kitle anlaşılamadı. Mesaj yazdırmak için brief’i değiştirin veya kuralı düzenleyin.'
  }
  if (audience.total === 0) {
    return 'Bu kitlede kimse yok. Mesaj yazdırmak için brief’i değiştirin veya kuralı düzenleyin.'
  }
  if (audience.sms + audience.email === 0) {
    return 'Bu kitlede SMS veya email izni olan kimse yok. Brief’i değiştirin veya kuralı düzenleyin.'
  }
  return undefined
}
