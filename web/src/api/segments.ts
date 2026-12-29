import type { Audience, Gap, Rule, Vocabulary } from '../segment/rule.ts'
import { getJSON, postJSON } from './http.ts'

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

/** Checks an edited rule. The gaps of the old rule stay, but unchecked. */
export function editSegment(rule: Rule, unsupported: Gap[]): Promise<SegmentProposal> {
  return postJSON('/segments/edit', { rule, unsupported })
}

export function getVocabulary(): Promise<Vocabulary> {
  return getJSON('/segments/vocabulary')
}
