import { computed, ref, shallowReactive } from 'vue'

const storageKey = 'dismissed-notices'
// Old ones are forgotten, so that the storage does not grow forever.
const maxRemembered = 200

/**
 * Remembers in this browser which notices the marketer has closed. Only
 * notices that need no decision may be closed; see ClosableNotice.vue.
 */
export function createDismissals(storage: () => Pick<Storage, 'getItem' | 'setItem'>) {
  const dismissed = ref(read())
  /** The notices that apply to the screen of now, closed or not. */
  const present = shallowReactive(new Map<symbol, string>())
  const hidden = computed(() => [...new Set(present.values())].filter(isDismissed))

  function read(): string[] {
    try {
      const saved: unknown = JSON.parse(storage().getItem(storageKey) ?? '[]')
      return Array.isArray(saved) ? saved.filter((id) => typeof id === 'string') : []
    } catch {
      return []
    }
  }

  function remember(ids: string[]) {
    dismissed.value = ids.slice(-maxRemembered)
    try {
      storage().setItem(storageKey, JSON.stringify(dismissed.value))
    } catch {
      // The browser keeps nothing. Then it holds until the page is left.
    }
  }

  function isDismissed(id: string): boolean {
    return dismissed.value.includes(id)
  }

  function dismiss(id: string) {
    remember([...dismissed.value.filter((other) => other !== id), id])
  }

  /** Shows the closed notices of the screen again. */
  function restoreHidden() {
    const shown = hidden.value
    remember(dismissed.value.filter((id) => !shown.includes(id)))
  }

  function forgetAll() {
    remember([])
  }

  return { present, hidden, isDismissed, dismiss, restoreHidden, forgetAll }
}

export const dismissals = createDismissals(() => window.localStorage)
