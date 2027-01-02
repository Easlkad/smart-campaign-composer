import { readonly, ref } from 'vue'

export type Theme = 'system' | 'light' | 'dark'

/** index.html reads the same key, before this code is loaded. */
const storageKey = 'theme'

/**
 * Remembers in this browser which colors the marketer wants. The attribute
 * data-theme carries the choice to tokens.css. Without it the system decides.
 */
export function createTheme(storage: () => Pick<Storage, 'getItem' | 'setItem'>, root: () => { dataset: DOMStringMap }) {
  const theme = ref(read())

  function read(): Theme {
    try {
      const saved = storage().getItem(storageKey)
      return saved === 'light' || saved === 'dark' ? saved : 'system'
    } catch {
      return 'system'
    }
  }

  function choose(next: Theme) {
    theme.value = next
    if (next === 'system') {
      delete root().dataset.theme
    } else {
      root().dataset.theme = next
    }
    try {
      storage().setItem(storageKey, next)
    } catch {
      // The browser keeps nothing. Then it holds until the page is left.
    }
  }

  return { theme: readonly(theme), choose }
}
