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

/** Counts of customers. The channels count only those who gave consent. */
export interface Audience {
  total: number
  sms: number
  email: number
}
