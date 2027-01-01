import type { SegmentProposal } from '../api/segments.ts'
import { selectsEveryone } from './rule.ts'

/** Whether the rule has no conditions because the audience was not understood. */
export function selectsEveryoneByAccident({ rule, unsupported }: Pick<SegmentProposal, 'rule' | 'unsupported'>): boolean {
  return selectsEveryone(rule) && unsupported.some((gap) => gap.reason !== 'message_language')
}

/** Says why no message should be written for a segment, or nothing. */
export function findObstacle(proposal: SegmentProposal): string | undefined {
  const { audience } = proposal
  if (selectsEveryoneByAccident(proposal)) {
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
