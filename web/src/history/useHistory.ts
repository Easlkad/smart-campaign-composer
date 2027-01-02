import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'

import { listHistory } from '../api/campaigns.ts'
import { errorMessage } from '../api/errorMessage.ts'
import { onRequestsResumed } from '../api/http.ts'
import type { HistoryEvent, HistoryPage } from './history.ts'

interface Shown extends HistoryPage {
  grouped: boolean
}

/**
 * Loads what has happened to a campaign. It does not look for news by itself,
 * because the question keeps the session alive. It asks again when the page
 * has changed the campaign, which the last argument tells.
 */
export function useHistory(campaignID: string, grouped: () => boolean, changes: () => unknown) {
  const answer = shallowRef<Shown>()
  const error = ref('')
  const loading = ref(false)
  let request = new AbortController()
  let failed: () => Promise<void> = loadNewest

  /** The old lines stay until the others are there, but not below an error about those. */
  const shown = computed(() => (error.value !== '' && answer.value?.grouped !== grouped() ? undefined : answer.value))

  function loadNewest(): Promise<void> {
    const wanted = grouped()
    return load(loadNewest, undefined, wanted, (page) => ({ ...(answer.value?.grouped === wanted ? joinOlder(page, answer.value) : page), grouped: wanted }))
  }

  async function loadOlder(): Promise<void> {
    const before = answer.value
    if (before?.next_cursor && !loading.value) {
      await load(loadOlder, before.next_cursor, before.grouped, (page) => ({ ...page, events: [...before.events, ...page.events], grouped: before.grouped }))
    }
  }

  async function load(again: () => Promise<void>, cursor: string | undefined, wanted: boolean, add: (page: HistoryPage) => Shown) {
    request.abort()
    request = new AbortController()
    const { signal } = request
    loading.value = true
    error.value = ''
    try {
      const page = await listHistory(campaignID, wanted, cursor, signal)
      if (signal.aborted) return
      answer.value = add(page)
    } catch (reason) {
      if (signal.aborted) return
      failed = again
      error.value = errorMessage(reason)
    }
    loading.value = false
  }

  watch([grouped, changes], loadNewest)
  const stopResuming = onRequestsResumed(loadNewest)
  onScopeDispose(() => {
    stopResuming()
    request.abort()
  })
  void loadNewest()

  return { shown, error, loading, loadOlder, retry: () => failed() }
}

/** Keeps the older lines that were loaded before, unless there is a gap between them and the new page. */
function joinOlder(page: HistoryPage, before: HistoryPage): HistoryPage {
  const last = page.events.at(-1)
  const older = last ? before.events.filter(({ number }) => number < last.group_start) : []
  return last && older[0]?.number === last.group_start - 1
    ? { events: [...page.events, ...older], next_cursor: before.next_cursor }
    : page
}

/** In a list of single edits, all edits of a group have the same start. */
export function keyOf(event: HistoryEvent, grouped: boolean): number {
  return grouped ? event.group_start : event.number
}
