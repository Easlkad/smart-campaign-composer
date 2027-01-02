import { nextTick, watch, type Ref, type WatchSource } from 'vue'

/**
 * Keeps the focus when a change takes away or moves the element that had it. It
 * stays on the same link, or else goes to what comes next. Otherwise whoever
 * uses the keyboard would start again at the top of the page.
 */
export function useKeptFocus(area: Readonly<Ref<HTMLElement | null>>, changes: WatchSource[], findNext: () => HTMLElement | null | undefined) {
  watch(changes, async () => {
    const before = document.activeElement
    const hadFocus = area.value?.contains(before) ?? false
    await nextTick()
    if (hadFocus && document.activeElement === document.body) {
      const address = before?.getAttribute('href')
      const sameLink = [...(area.value?.querySelectorAll('a') ?? [])].find((link) => link.getAttribute('href') === address)
      const next = sameLink ?? findNext()
      next?.focus({ preventScroll: true })
    }
  })
}
