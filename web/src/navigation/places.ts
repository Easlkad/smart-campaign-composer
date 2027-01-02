import { nextTick } from 'vue'

/** Where somebody was on a page when they left it. */
interface Place {
  top: number
  /** The address of the link that had the focus, usually the one that was followed. */
  link?: string
}

interface EntryState {
  key: string
}

const storageKey = 'places'
const patienceMs = 10_000
const activity = ['keydown', 'pointerdown', 'wheel', 'touchstart']
/** By entry of the history. */
const places = readPlaces()
let current = readEntry()
let stopReturning = () => {}

// The browser would scroll before the list is there, and then give up.
window.history.scrollRestoration = 'manual'
window.addEventListener('pagehide', () => {
  rememberPlace()
  savePlaces()
})

/** Call before the address changes. */
export function leavePlace() {
  stopReturning()
  rememberPlace()
}

/** The state of a new entry in the history. */
export function newEntry(): EntryState {
  current = { key: createKey() }
  return current
}

/** Call after the browser has gone to another entry. */
export function returnToPlace() {
  stopReturning()
  rememberPlace()
  current = readEntry()
  goTo(places.get(current.key) ?? { top: 0 })
}

/** Call when the page has been loaded. */
export function resumePlace() {
  const place = places.get(current.key)
  if (place) goTo(place)
}

/**
 * The content may arrive later, so this tries again with every change. Whoever
 * has started to do something else in the meantime is left alone.
 */
function goTo({ top, link }: Place) {
  const observer = new MutationObserver(attempt)
  const timeout = setTimeout(stop, patienceMs)

  function attempt() {
    const target = link === undefined ? undefined : findLink(link)
    // Only from where the navigation has put the focus.
    if (target && document.activeElement?.id === 'title') target.focus({ preventScroll: true })
    window.scrollTo(0, top)
    if (target || (link === undefined && Math.abs(window.scrollY - top) <= 1)) stop()
  }

  function stop() {
    observer.disconnect()
    clearTimeout(timeout)
    for (const type of activity) window.removeEventListener(type, stop, true)
    stopReturning = () => {}
  }

  stopReturning = stop
  for (const type of activity) window.addEventListener(type, stop, { capture: true, passive: true })
  observer.observe(document.body, { childList: true, characterData: true, subtree: true })
  void nextTick(() => {
    if (stopReturning === stop) attempt()
  })
}

function rememberPlace() {
  const link = document.activeElement?.closest('main a')?.getAttribute('href') ?? undefined
  places.set(current.key, { top: window.scrollY, link })
}

/** For this tab only, and without the links: they say which campaigns were opened. */
function savePlaces() {
  try {
    const tops = [...places].map(([key, { top }]) => [key, { top }])
    window.sessionStorage.setItem(storageKey, JSON.stringify(tops))
  } catch {
    // The browser keeps nothing. Then a reload starts at the top.
  }
}

function readPlaces(): Map<string, Place> {
  try {
    return new Map(JSON.parse(window.sessionStorage.getItem(storageKey) ?? '[]') as [string, Place][])
  } catch {
    return new Map()
  }
}

function readEntry(): EntryState {
  const state = window.history.state as EntryState | null
  if (state?.key) return state
  const entry = { key: createKey() }
  window.history.replaceState(entry, '')
  return entry
}

function createKey(): string {
  return String(Math.random())
}

function findLink(address: string): HTMLElement | undefined {
  return [...document.querySelectorAll<HTMLElement>('main a')].find((link) => link.getAttribute('href') === address)
}
