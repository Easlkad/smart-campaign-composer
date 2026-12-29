// The JSON shapes of backend/internal/campaign.

import type { Content } from '../content/content.ts'
import type { Gap, Rule } from '../segment/rule.ts'

/** Where a campaign came from. It never changes. */
export interface Origin {
  brief: string
  unsupported: Gap[]
}

/** The part that can change until the approval. */
export interface Draft {
  rule: Rule
  content: Content
}

/** What the marketer decides at the approval. */
export interface Decision {
  gapsAccepted: boolean
  scheduledAt: string | null
}

export interface Campaign extends Origin, Draft {
  id: string
  version: number
  approved_at: string | null
  /** The time of the first message, or null when sending began right after the approval. */
  scheduled_at: string | null
  stopped_at: string | null
  /** Whether the approval has accepted the unsupported parts. */
  gaps_accepted: boolean
  messages: { sms: number; email: number }
}
