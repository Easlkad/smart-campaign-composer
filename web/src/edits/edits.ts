// The JSON shapes of docs/api/campaign-edits.md.

import type { Draft } from '../campaign/campaign.ts'
import type { ContentDraft, ContentProgress, FieldName } from '../content/content.ts'
import type { Variant } from '../content/variants.ts'
import type { Changes } from '../history/history.ts'
import type { Audience, Rule } from '../segment/rule.ts'

/** The email is its subject and its text together. */
export type Channel = 'sms' | 'email'

/** Where on the page an instruction was given, which is also where its proposal opens. */
export type EditPlace = 'campaign' | 'translation' | Channel

/** Which texts an edit may touch. What is left out sets no limit. */
export interface EditScope {
  languages?: string[]
  channels?: Channel[]
  variants?: Variant[]
}

/** What a person asks for. Without a scope it is about the whole campaign. */
export interface EditRequest {
  instruction: string
  scope: EditScope | null
}

/** A part of the instruction that is not in the proposal, in the words of the person. */
export interface Unfulfilled {
  quote: string
  /** The api may learn reasons that this page does not know yet. */
  reason: string
}

/** Which text of the campaign it is. */
interface TextKey {
  language: string
  variant: Variant
}

/** What is going to change. It arrives before the texts are written. */
export interface EditPlan {
  rule: Rule
  languages: string[]
  texts: (TextKey & { fields: FieldName[]; translated_from: string | null })[]
  /** How many proposals will follow. */
  alternatives: number
  unfulfilled: Unfulfilled[]
}

export interface EditProgress extends ContentProgress, TextKey {
  alternative: number
}

export interface PeopleCount {
  total: number
  sms: number
  email: number
}

export interface AudienceChange {
  before: Audience
  after: Audience
  /** The same total can still be other people. */
  joined: PeopleCount
  left: PeopleCount
}

export interface EditProposal {
  /** Null when nothing would change, so there is nothing to accept. */
  proposal_id: string | null
  alternative: number
  scope: EditScope | null
  instruction: string
  draft: Draft
  changes: Changes
  audience: AudienceChange
  /** The review of every text that was written. */
  checks: (TextKey & { draft: ContentDraft })[]
  /** Texts such as "tr.b" that were written for the old audience and stay as they are. */
  outdated: string[]
  unfulfilled: Unfulfilled[]
}
