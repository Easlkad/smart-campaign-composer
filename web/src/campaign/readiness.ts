import type { ContentDraft } from '../content/content.ts'

/** Whether a campaign can be approved, or what is still in the way. */
export type Readiness = 'ready' | 'editing' | 'busy' | 'invalid' | 'failed'

export function findReadiness(state: {
  /** Undefined while the texts are being checked. */
  review: ContentDraft | undefined
  upToDate: boolean
  failed: boolean
  /** The rule is open for editing. */
  editing: boolean
}): Readiness {
  if (state.failed) return 'failed'
  if (state.editing) return 'editing'
  if (state.review === undefined) return 'busy'
  if (state.review.problems.length > 0) return 'invalid'
  return state.upToDate ? 'ready' : 'busy'
}
