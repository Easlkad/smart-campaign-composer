import { ref } from 'vue'

import { stopCampaign } from '../api/campaigns.ts'
import { errorMessage } from '../api/errorMessage.ts'

/** Stops one approved campaign. After an error it is safe to try again. */
export function useStop(campaignID: string, alreadyStopped: boolean) {
  const stopped = ref(alreadyStopped)
  const stopping = ref(false)
  const error = ref('')

  async function stop() {
    stopping.value = true
    error.value = ''
    try {
      await stopCampaign(campaignID)
      stopped.value = true
    } catch (reason) {
      error.value = errorMessage(reason)
    } finally {
      stopping.value = false
    }
  }

  return { stopped, stopping, error, stop }
}
