import { nextTick, watch, type Ref } from 'vue'

import type { EditPlace } from './edits.ts'
import type { useEditProposal } from './useEditProposal.ts'

/**
 * The buttons and the proposal take turns in the same place, and the focus
 * must not get lost in between. After a failure it returns to the field, if there is one.
 */
export function useEditFocus({ phase, place }: ReturnType<typeof useEditProposal>, isHere: (place: EditPlace) => boolean, box: Ref<HTMLElement | null>, field?: Ref<HTMLElement | null>) {
  watch(phase, async (now, before) => {
    if (!isHere(place.value)) return
    await nextTick()
    if (document.activeElement !== document.body && document.activeElement !== box.value) return
    const failed = now === 'idle' && before === 'preparing'
    const target = (failed && field?.value) || box.value
    target?.focus({ preventScroll: true })
    // A long proposal leaves the page scrolled far below the place that it stood in.
    if (now === 'idle') target?.scrollIntoView({ block: 'nearest' })
  })
}
