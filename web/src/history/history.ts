// The JSON shapes of docs/api/campaign-history.md.

import type { Draft, Person } from '../campaign/campaign.ts'
import type { Variant } from '../content/variants.ts'

export type EventKind =
  | 'created' | 'edited' | 'restored' | 'approval_requested' | 'request_ended' | 'approved'
  | 'scheduled' | 'cancelled' | 'stopped' | 'declined' | 'tracking_started' | 'instructed'

export interface TextChange {
  language: string
  variant: Variant
  /** "checked" means that only the judgement about the text is different. */
  change: 'added' | 'removed' | 'edited' | 'checked'
}

export interface Changes {
  rule: boolean
  angle_b: boolean
  languages: boolean
  instructions?: boolean
  texts: TextChange[]
}

/** One line of the history, which may stand for several edits of one person. */
export interface HistoryEvent {
  /** Grows when the group gets another edit. */
  number: number
  /** The number of the first edit in the group. It never changes. */
  group_start: number
  /** The api may learn kinds that this page does not know yet. */
  kind: EventKind | (string & {})
  version: number
  previous_version: number | null
  saves: number
  began_at: string
  at: string
  /** Null when nobody is known. */
  by: Person | null
  /** Null when there is nothing to compare. */
  changes: Changes | null
  details: {
    gaps_accepted?: boolean
    everyone_accepted?: boolean
    groups_accepted?: boolean
    fallbacks_accepted?: string[]
    scheduled_at?: string
    from_version?: number
    instruction?: string
    /** The parts of the instruction that could not be done. */
    unfulfilled?: string[]
  }
}

/** A version of the draft as it was saved. */
export interface Revision extends Draft {
  version: number
  at: string
  by: Person | null
}

/** The newest events first. */
export interface HistoryPage {
  events: HistoryEvent[]
  /** Null when there is nothing older. */
  next_cursor: string | null
}
