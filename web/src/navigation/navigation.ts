import { onScopeDispose, readonly, ref, shallowRef } from 'vue'

import { onlySearchDiffers, pathOf, readRoute, type Route } from './routes.ts'

const route = shallowRef<Route>(readRoute(window.location))
/** Grows with every visit, so that opening a screen again starts it afresh. */
const visit = ref(0)
let mayLeave = () => true
let finish = async () => true

window.addEventListener('popstate', () => {
  const next = readRoute(window.location)
  if (onlySearchDiffers(route.value, next)) {
    route.value = next
  } else if (mayLeave()) {
    show(next)
  } else {
    // The browser has already changed the address.
    window.history.pushState(null, '', pathOf(route.value))
  }
})

export const currentRoute = readonly(route)
export const currentVisit = readonly(visit)

export function openRoute(next: Route) {
  if (mayLeave()) {
    window.history.pushState(null, '', pathOf(next))
    show(next)
    window.scrollTo(0, 0)
  }
}

/** Adds a step to the history that stays on the open screen. */
export function pushRoute(next: Route) {
  window.history.pushState(null, '', pathOf(next))
  route.value = next
}

/** Corrects the address of the screen that is already open. */
export function replaceRoute(next: Route) {
  window.history.replaceState(null, '', pathOf(next))
  route.value = next
}

/**
 * Asks the open screen before it is left. Whoever signs out also waits until
 * the screen has finished its last requests, and stays if they fail.
 */
export function guardLeaving(guard: () => boolean, finishRequests: () => Promise<boolean>) {
  mayLeave = guard
  finish = finishRequests
  onScopeDispose(() => {
    if (mayLeave === guard) {
      mayLeave = () => true
      finish = async () => true
    }
  })
}

/** For leaving the whole application instead of one screen. */
export function mayLeaveScreen(): boolean {
  return mayLeave()
}

export function finishScreen(): Promise<boolean> {
  return finish()
}

function show(next: Route) {
  route.value = next
  visit.value++
}
