import { onScopeDispose, readonly, ref, shallowRef } from 'vue'

import { pathOf, readRoute, type Route } from './routes.ts'

const route = shallowRef<Route>(readRoute(window.location.pathname))
/** Grows with every visit, so that opening a screen again starts it afresh. */
const visit = ref(0)
let mayLeave = () => true

window.addEventListener('popstate', () => {
  if (mayLeave()) {
    show(readRoute(window.location.pathname))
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

/** Corrects the address of the screen that is already open. */
export function replaceRoute(next: Route) {
  window.history.replaceState(null, '', pathOf(next))
  route.value = next
}

/** Asks the open screen before it is left. */
export function guardLeaving(guard: () => boolean) {
  mayLeave = guard
  onScopeDispose(() => {
    if (mayLeave === guard) {
      mayLeave = () => true
    }
  })
}

function show(next: Route) {
  route.value = next
  visit.value++
}
