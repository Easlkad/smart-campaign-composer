import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'

import { listCampaigns, searchCampaigns, type CampaignPage } from '../api/campaigns.ts'
import { errorMessage } from '../api/errorMessage.ts'
import { ApiError, onRequestsResumed } from '../api/http.ts'
import { stateOf, type CampaignSummary } from './summary.ts'

const refreshDelayMs = 5000
/** How often the list is looked at while nothing is sent, because somebody may ask for an approval. */
const longestDelayMs = 60_000

/** An answer, and what it belongs to. */
interface Shown {
  query: string | undefined
  campaigns: CampaignSummary[]
  /** Undefined for the campaigns in their groups. */
  page?: CampaignPage
}

/**
 * Keeps the list up to date, often while messages are sent and rarely
 * otherwise. The query is undefined for the campaigns in their groups. When it
 * changes, the old campaigns stay until the new ones are there.
 */
export function useCampaignList(query: () => string | undefined, onPageLost: () => void) {
  const answer = shallowRef<Shown>()
  const error = ref('')
  /** Somebody waits for it, other than for a refresh. */
  const loading = ref(false)
  let request = new AbortController()
  let timer: ReturnType<typeof setTimeout> | undefined

  /** What was found with other filters must not stand below an error about these. */
  const shown = computed(() => (error.value !== '' && answer.value?.query !== query() ? undefined : answer.value))

  async function load() {
    clearTimeout(timer)
    request.abort()
    request = new AbortController()
    const { signal } = request
    try {
      const next = await ask(query(), signal)
      if (signal.aborted) return
      if (isBeyondTheEnd(next)) {
        onPageLost()
        return // The first page is asked for now.
      }
      answer.value = next
      error.value = ''
      loading.value = false
    } catch (reason) {
      if (signal.aborted) return
      if (isAboutCursor(reason)) {
        onPageLost()
        return
      }
      loading.value = false
      error.value = errorMessage(reason)
      if (reason instanceof ApiError && reason.code === 'not_signed_in') {
        return // It goes on when somebody has signed in.
      }
    }
    timer = setTimeout(refresh, findDelay(answer.value?.campaigns ?? []))
  }

  function start() {
    loading.value = true
    return load()
  }

  function refresh() {
    if (document.hidden) {
      // Nobody is looking. The question costs nothing, the list does.
      timer = setTimeout(refresh, refreshDelayMs)
    } else {
      void load()
    }
  }

  watch(query, () => {
    error.value = ''
    void start()
  })
  const stopResuming = onRequestsResumed(load)
  onScopeDispose(() => {
    stopResuming()
    request.abort()
    clearTimeout(timer)
  })
  void start()

  return { shown, error, loading, retry: start }
}

async function ask(query: string | undefined, signal: AbortSignal): Promise<Shown> {
  if (query === undefined) return { query, campaigns: await listCampaigns(signal) }
  const page = await searchCampaigns(query, signal)
  return { query, campaigns: page.campaigns, page }
}

/** Everything after the cursor may be gone by now, although there are campaigns before it. */
function isBeyondTheEnd({ page }: Shown): boolean {
  return page !== undefined && page.campaigns.length === 0 && page.total > 0
}

/** Somebody may have changed the address by hand. */
function isAboutCursor(reason: unknown): boolean {
  return reason instanceof ApiError && reason.code === 'invalid_filter' && Array.isArray(reason.details) && reason.details.includes('cursor')
}

function findDelay(campaigns: CampaignSummary[]): number {
  const waiting = campaigns.filter((campaign) => campaign.waiting > 0)
  if (waiting.length === 0) return longestDelayMs
  if (waiting.some((campaign) => stateOf(campaign) !== 'scheduled')) return refreshDelayMs
  const nextStart = Math.min(...waiting.map((campaign) => Date.parse(campaign.scheduled_at!)))
  return Math.min(Math.max(nextStart - Date.now(), refreshDelayMs), longestDelayMs)
}
