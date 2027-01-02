import { ref, shallowRef } from 'vue'

import { stopCampaign } from '../api/campaigns.ts'
import { errorMessage } from '../api/errorMessage.ts'
import type { Person } from './campaign.ts'

/** Stops one approved campaign. After an error it is safe to try again. */
export function useStop(campaignID: string, alreadyStopped: boolean) {
  const stopped = ref(alreadyStopped)
  /** Known after stopping it here. */
  const stoppedBy = shallowRef<Person | null>(null)
  const stopping = ref(false)
  const error = ref('')

  async function stop() {
    stopping.value = true
    error.value = ''
    try {
      stoppedBy.value = (await stopCampaign(campaignID)).stopped_by
      stopped.value = true
    } catch (reason) {
      error.value = errorMessage(reason)
    } finally {
      stopping.value = false
    }
  }

  return { stopped, stoppedBy, stopping, error, stop }
}
