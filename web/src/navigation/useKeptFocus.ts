import { nextTick, watch, type Ref, type WatchSource } from 'vue'

/**
 * Moves the focus on when a change takes away the element that had it.
 * Otherwise whoever uses the keyboard would start again at the top of the page.
 */
export function useKeptFocus(area: Readonly<Ref<HTMLElement | null>>, changes: WatchSource[], findNext: () => HTMLElement | null | undefined) {
  watch(changes, async () => {
    const hadFocus = area.value?.contains(document.activeElement) ?? false
    await nextTick()
    if (hadFocus && document.activeElement === document.body) {
      findNext()?.focus({ preventScroll: true })
    }
  })
}
