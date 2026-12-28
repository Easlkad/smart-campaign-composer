import type { Audience, Rule } from '../segment/rule.ts'
import { postJSON } from './http.ts'

export interface SegmentProposal {
  rule: Rule
  /** Parts of the brief that the rule cannot express. */
  unsupported: string[]
  audience: Audience
}

export function composeSegment(brief: string): Promise<SegmentProposal> {
  return postJSON('/segments/compose', { brief })
}
