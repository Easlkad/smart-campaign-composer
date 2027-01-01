import { onScopeDispose, shallowRef, watch } from 'vue'

import { countVariants } from '../api/campaigns.ts'
import type { Campaign } from '../campaign/campaign.ts'
import type { VariantCounts } from './variants.ts'

/** Follows how the A/B test of a saved campaign divides its customers. */
export function useVariantCounts(campaign: () => Campaign | undefined) {
  const counts = shallowRef<VariantCounts>()
  const failed = shallowRef(false)
  let request = new AbortController()

  // Only the rule and the approval change the numbers, but every new version
  // is asked for, because that is simple and cheap.
  watch(() => [campaign()?.id, campaign()?.version, campaign()?.approved_at, campaign()?.angle_b], async () => {
    const current = campaign()
    request.abort()
    request = new AbortController()
    const { signal } = request
    failed.value = false
    if (current === undefined || current.angle_b === '') {
      counts.value = undefined
      return
    }
    try {
      const latest = await countVariants(current.id, signal)
      if (!signal.aborted) {
        counts.value = latest
      }
    } catch {
      if (!signal.aborted) {
        counts.value = undefined
        failed.value = true
      }
    }
  }, { immediate: true })

  onScopeDispose(() => request.abort())

  return { counts, failed }
}
