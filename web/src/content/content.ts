// The JSON shapes of backend/internal/content and backend/internal/compose.

import type { Rule } from '../segment/rule.ts'
import type { Variant } from './variants.ts'

export interface Content {
  sms: string
  email_subject: string
  email_body: string
}

/** The content of one variant in one language, a two-letter code such as "tr". */
export interface Text extends Content {
  language: string
  variant: Variant
  /** The rule that it was written for or checked against, null for the one of the campaign. */
  written_for: Rule | null
  /** Whether the marketer has changed it by hand. */
  edited: boolean
  /** Whether text A was written again after the marketer had edited this text B. */
  recheck: boolean
}

export type FieldName = keyof Content

/** In the order in which they are shown. */
export const fieldLabels: Record<FieldName, string> = { sms: 'SMS', email_subject: 'Email konusu', email_body: 'Email metni' }

/**
 * The length counts the longest customer values instead of the variables, so
 * no customer gets a longer text. Those of all customers are used first, and
 * only a text that is too long with them is counted for its audience.
 */
export interface FieldSize {
  length: number
  limit: number
}

export interface Problem {
  path: FieldName
  code: string
  value?: string
}

/** The next piece of one field while the model is writing. */
export interface ContentProgress extends FieldSize {
  field: FieldName
  text: string
}

/** The texts as one customer would receive them. */
export interface Preview {
  first_name: string
  last_name: string
  city: string
  content: Content
}

export interface ContentDraft {
  content: Content
  sizes: Record<FieldName, FieldSize>
  sms_size: { encoding: string; parts: number }
  /** The content must not be sent while it has problems. */
  problems: Problem[]
  /** Warnings only ask for attention. */
  warnings: Problem[]
  previews: Preview[]
  /** The text was written for another audience. */
  outdated: boolean
}
