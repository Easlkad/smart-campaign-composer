import { computed, onScopeDispose, ref, watch } from 'vue'

import { isFiltered, noFilters, readFilters, writeFilters, type CampaignFilters } from './filters.ts'

const typingPauseMs = 300

interface History {
  push: (search: string) => void
  replace: (search: string) => void
}

/** Keeps the filters in the address, so that they survive a reload, the back button and a shared link. */
export function useCampaignFilters(search: () => string, history: History) {
  const filters = computed(() => readFilters(search()))
  /** What is being typed. It reaches the filters after a pause. */
  const text = ref(filters.value.text)
  let timer: ReturnType<typeof setTimeout> | undefined

  function type(typed: string) {
    text.value = typed
    clearTimeout(timer)
    timer = setTimeout(applyText, typingPauseMs)
  }

  function applyText() {
    change({})
  }

  /** Takes along what has been typed so far. */
  function change(changed: Partial<CampaignFilters>) {
    clearTimeout(timer)
    const before = filters.value
    const next = { ...before, text: text.value.trim(), ...changed }
    const address = writeFilters(next)
    if (address === writeFilters(before)) return
    // A longer or shorter text is still the same search. Going back should not take it apart.
    const refinesText = before.text !== '' && next.text !== '' && before.text !== next.text
    if (refinesText) history.replace(address)
    else history.push(address)
  }

  /** The plain list stays, when it was open without filters. */
  function clear() {
    change({ ...noFilters, all: filters.value.all })
    text.value = ''
  }

  // The address also changes by the back button.
  watch(filters, ({ text: applied }) => {
    if (applied !== text.value.trim()) {
      clearTimeout(timer)
      text.value = applied
    }
  }, { flush: 'sync' })
  onScopeDispose(() => clearTimeout(timer))

  const active = computed(() => isFiltered(filters.value))
  return { filters, text, active, type, applyText, change, clear }
}
