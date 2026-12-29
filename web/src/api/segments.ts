import type { Audience, Gap, Rule } from '../segment/rule.ts'
import { postJSON } from './http.ts'

export interface SegmentProposal {
  rule: Rule
  /** Parts of the brief that the rule cannot express. */
  unsupported: Gap[]
  audience: Audience
}

export function countAudience(rule: Rule): Promise<Audience> {
  return postJSON('/segments/audience', { rule })
}

export function composeSegment(brief: string): Promise<SegmentProposal> {
  return postJSON('/segments/compose', { brief })
}
