import { ref } from 'vue'

import { errorMessage } from '../api/errorMessage.ts'
import { composeSegment, type SegmentProposal } from '../api/segments.ts'

/** Holds the segment of the last brief and how its request is going. */
export function useSegmentProposal() {
  const proposal = ref<SegmentProposal>()
  const loading = ref(false)
  const error = ref('')

  async function compose(brief: string) {
    // An old segment next to a new brief could be approved by mistake.
    proposal.value = undefined
    error.value = ''
    loading.value = true
    try {
      proposal.value = await composeSegment(brief)
    } catch (reason) {
      error.value = errorMessage(reason)
    } finally {
      loading.value = false
    }
  }

  return { proposal, loading, error, compose }
}
