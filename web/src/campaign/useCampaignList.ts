import { onScopeDispose, ref, shallowRef } from 'vue'

import { listCampaigns } from '../api/campaigns.ts'
import { errorMessage } from '../api/errorMessage.ts'
import { stateOf, type CampaignSummary } from './summary.ts'

const refreshDelayMs = 5000

/** Keeps the list up to date as long as some campaign is being sent. */
export function useCampaignList() {
  const campaigns = shallowRef<CampaignSummary[]>()
  const error = ref('')
  let timer: ReturnType<typeof setTimeout> | undefined
  let left = false

  async function load() {
    clearTimeout(timer)
    try {
      campaigns.value = await listCampaigns()
      error.value = ''
    } catch (reason) {
      error.value = errorMessage(reason)
    }
    if (!left && campaigns.value?.some((campaign) => stateOf(campaign) === 'sending')) {
      timer = setTimeout(refresh, refreshDelayMs)
    }
  }

  function refresh() {
    if (document.hidden) {
      // Nobody is looking. The question costs nothing, the list does.
      timer = setTimeout(refresh, refreshDelayMs)
    } else {
      void load()
    }
  }

  onScopeDispose(() => {
    left = true
    clearTimeout(timer)
  })
  void load()

  return { campaigns, error, load }
}
