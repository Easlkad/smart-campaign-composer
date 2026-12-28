import { ref } from 'vue'

import { errorMessage } from '../api/errorMessage.ts'
import { composeSegment, type SegmentProposal } from '../api/segments.ts'

/** Holds the segment of the last brief and how its request is going. */
export function useSegmentProposal() {
  /** The brief that the proposal belongs to. */
  const brief = ref('')
  const proposal = ref<SegmentProposal>()
  const loading = ref(false)
  const error = ref('')

  async function compose(newBrief: string) {
    // An old segment next to a new brief could be approved by mistake.
    proposal.value = undefined
    brief.value = newBrief
    error.value = ''
    loading.value = true
    try {
      proposal.value = await composeSegment(newBrief)
    } catch (reason) {
      error.value = errorMessage(reason)
    } finally {
      loading.value = false
    }
  }

  return { brief, proposal, loading, error, compose }
}
