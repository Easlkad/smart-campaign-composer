import { watch, type Ref } from 'vue'

/** Puts the focus back to where it was before the page was covered. */
export function useReturningFocus(covered: Ref<boolean>) {
  let before: Element | null = null

  // The covered page loses the focus with the next render.
  watch(covered, (isCovered) => {
    if (isCovered) {
      before = document.activeElement
    }
  }, { flush: 'sync' })

  watch(covered, (isCovered) => {
    if (!isCovered && before instanceof HTMLElement) {
      before.focus({ preventScroll: true })
    }
  }, { flush: 'post' })
}
