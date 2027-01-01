// The JSON shapes of backend/internal/segment.

export interface Range {
  min?: number
  max?: number
}

interface Activity {
  count: Range
  within_days: number
  category?: string
}

export type Condition =
  | { type: 'city'; cities: string[] }
  | ({ type: 'carts' } & Activity)
  | ({ type: 'orders' } & Activity)
  | { type: 'total_spent'; amount_try: Range; within_days: number }
  | { type: 'membership'; days: Range }

/** A customer must meet every condition. An empty list selects everyone. */
export interface Rule {
  conditions: Condition[]
}

/** A part of the brief that the rule cannot express. */
export interface Gap {
  quote: string
  reason: 'unknown_value' | 'not_selectable' | 'alternative' | 'instruction' | 'message_language'
  /** The index of the condition that stands in for the part, or null when it was left out. */
  replaced_by: number | null
  /**
   * Compares the selected customers to those that the brief means. Unchecked
   * when the marketer has edited the rule since.
   */
  effect: 'wider' | 'narrower' | 'unclear' | 'none' | 'unchecked'
}

/** The values that exist in the customer data. */
export interface Vocabulary {
  cities: string[]
  categories: string[]
}

/** Counts of customers. The channels count only those who gave consent. */
export interface Audience {
  total: number
  sms: number
  email: number
  /** The same customers, split by the language that they speak. */
  languages: LanguageAudience[]
}

export interface LanguageAudience {
  /** Empty when nobody knows it. */
  language: string
  /** The language that they should be written to in. */
  text_language: string
  total: number
  sms: number
  email: number
}
