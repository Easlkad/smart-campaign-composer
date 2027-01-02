import { onScopeDispose, ref, shallowRef } from 'vue'

import { listCampaigns } from '../api/campaigns.ts'
import { errorMessage } from '../api/errorMessage.ts'
import { ApiError, onRequestsResumed } from '../api/http.ts'
import { stateOf, type CampaignSummary } from './summary.ts'

const refreshDelayMs = 5000
/** Scheduled campaigns are looked at again this often, until their start is near. */
const longestDelayMs = 60_000

/** Keeps the list up to date as long as some campaign has waiting messages. */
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
      if (reason instanceof ApiError && reason.code === 'not_signed_in') {
        return // It goes on when somebody has signed in.
      }
    }
    const delay = findDelay(campaigns.value ?? [])
    if (!left && delay !== undefined) {
      timer = setTimeout(refresh, delay)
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

  const stopResuming = onRequestsResumed(load)
  onScopeDispose(() => {
    stopResuming()
    left = true
    clearTimeout(timer)
  })
  void load()

  return { campaigns, error, load }
}

function findDelay(campaigns: CampaignSummary[]): number | undefined {
  const waiting = campaigns.filter((campaign) => campaign.waiting > 0)
  if (waiting.length === 0) return undefined
  if (waiting.some((campaign) => stateOf(campaign) !== 'scheduled')) return refreshDelayMs
  const nextStart = Math.min(...waiting.map((campaign) => Date.parse(campaign.scheduled_at!)))
  return Math.min(Math.max(nextStart - Date.now(), refreshDelayMs), longestDelayMs)
}
