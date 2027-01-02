import { ref } from 'vue'

import { stopCampaign } from '../api/campaigns.ts'
import { errorMessage } from '../api/errorMessage.ts'
import type { Campaign } from './campaign.ts'

/** Stops one approved campaign. After an error it is safe to try again. */
export function useStop(campaignID: string, onStopped: (campaign: Campaign) => void) {
  const stopping = ref(false)
  const error = ref('')

  async function stop() {
    stopping.value = true
    error.value = ''
    try {
      onStopped(await stopCampaign(campaignID))
    } catch (reason) {
      error.value = errorMessage(reason)
    } finally {
      stopping.value = false
    }
  }

  return { stopping, error, stop }
}
