import type { ContentDraft } from '../content/content.ts'

/** Whether a campaign can be approved, or what is still in the way. */
export type Readiness = 'ready' | 'brief_changed' | 'editing' | 'unclear_or' | 'busy' | 'invalid' | 'outdated' | 'failed'

export function findReadiness(state: {
  /** One for each text, undefined while it is being checked. */
  reviews: (ContentDraft | undefined)[]
  /** A text is being written. */
  writing: boolean
  /** One of the texts was written for another audience and not checked since. */
  outdated: boolean
  upToDate: boolean
  failed: boolean
  /** The rule is open for editing. */
  editing: boolean
  /** Nobody has said yet how the "or" of the rule is meant. */
  unclearOr: boolean
  /** The brief on the screen is no longer the one that the campaign was made from. */
  briefChanged: boolean
}): Readiness {
  if (state.failed) return 'failed'
  if (state.briefChanged) return 'brief_changed'
  if (state.editing) return 'editing'
  if (state.unclearOr) return 'unclear_or'
  if (state.reviews.some((review) => review && review.problems.length > 0)) return 'invalid'
  if (state.writing || state.reviews.includes(undefined)) return 'busy'
  if (state.outdated) return 'outdated'
  return state.upToDate ? 'ready' : 'busy'
}
