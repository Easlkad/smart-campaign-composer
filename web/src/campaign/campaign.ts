// The JSON shapes of backend/internal/campaign.

import type { Text } from '../content/content.ts'
import type { Angle } from '../content/variants.ts'
import type { EditScope } from '../edits/edits.ts'
import type { Gap, Rule } from '../segment/rule.ts'

export interface Person {
  username: string
  name: string
}

/** Where a campaign came from. It never changes. */
export interface Origin {
  brief: string
  /** The language of the brief. Customers without a text of their own get it. */
  language: string
  unsupported: Gap[]
}

/** A part of an accepted instruction that later texts have to follow as well, but only those in its scope. */
export interface StoredInstruction {
  text: string
  scope: EditScope | null
}

/** The part that can change until the approval. */
export interface Draft {
  rule: Rule
  /** The languages that the campaign is written in. Everybody else gets the main one. */
  languages: string[]
  texts: Text[]
  /** The angle of text B, empty without an A/B test. */
  angle_b: Angle | ''
  /** The oldest first. Left out of a save, they stay as they are. */
  instructions?: StoredInstruction[]
}

/** What is decided at the approval. */
export interface Decision {
  gapsAccepted: boolean
  /** Whether a rule without conditions is meant. */
  everyoneAccepted: boolean
  /** Whether the "or" of the rule is read as the marketer means it. */
  groupsAccepted: boolean
  /** Languages whose missing text may be replaced by the main one. */
  fallbacksAccepted: string[]
  scheduledAt: string | null
}

/** What came of replacing the whole draft at once. */
export interface ReplaceResult {
  /** Empty when it has worked. */
  error: string
  /** False when the new draft is the same as the one of now. */
  changed: boolean
}

export interface Campaign extends Origin, Draft {
  id: string
  version: number
  created_at: string
  approved_at: string | null
  /** The time of the first message, or null when sending began right after the approval. */
  scheduled_at: string | null
  stopped_at: string | null
  /** Why the model has refused one of the texts, empty otherwise. Such a campaign is never approved. */
  declined: string
  /** Whether the approval has accepted the unsupported parts. */
  gaps_accepted: boolean
  fallbacks_accepted: string[]
  messages: { sms: number; email: number }
  /** Null means that it has not happened, or happened before there were users. */
  created_by: Person | null
  /** Both are null without a request, and again after an edit. They stay after the approval. */
  approval_requested_at: string | null
  approval_requested_by: Person | null
  approved_by: Person | null
  stopped_by: Person | null
}
