import type { Audience, Gap, Reading, Rule, Vocabulary } from '../segment/rule.ts'
import { getJSON, postJSON } from './http.ts'

export interface SegmentProposal {
  /** The language of the brief, which is the main one of the campaign. */
  language: string
  rule: Rule
  /** Parts of the brief that the rule cannot express. */
  unsupported: Gap[]
  /** The languages that the campaign is written in, the main one first. */
  languages: string[]
  audience: Audience
}

export function countAudience(rule: Rule, language: string, signal?: AbortSignal): Promise<Audience> {
  return postJSON('/segments/audience', { rule, language }, signal)
}

export function composeSegment(brief: string): Promise<SegmentProposal> {
  return postJSON('/segments/compose', { brief })
}

/** Checks an edited rule. The gaps of the old rule stay, but unchecked. */
export function editSegment(rule: Rule, { unsupported, language }: SegmentProposal): Promise<Omit<SegmentProposal, 'languages'>> {
  return postJSON('/segments/edit', { rule, unsupported, language })
}

/** The ways to understand the "or" of a rule. The rule itself is the first. */
export async function listReadings(rule: Rule, signal: AbortSignal): Promise<Reading[]> {
  return (await postJSON<{ readings: Reading[] }>('/segments/readings', { rule }, signal)).readings
}

export function getVocabulary(): Promise<Vocabulary> {
  return getJSON('/segments/vocabulary')
}
