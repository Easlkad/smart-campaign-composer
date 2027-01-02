import { onScopeDispose, ref, shallowRef } from 'vue'

import { listCreators } from '../api/campaigns.ts'
import { onRequestsResumed } from '../api/http.ts'
import type { Person } from './campaign.ts'

/** Loads the names for a filter. The list works without them, so a failure is only told where they are missing. */
export function useCreators() {
  const creators = shallowRef<Person[]>([])
  const failed = ref(false)

  async function load() {
    try {
      creators.value = await listCreators()
      failed.value = false
    } catch {
      failed.value = true
    }
  }

  onScopeDispose(onRequestsResumed(load))
  void load()

  return { creators, failed, load }
}
