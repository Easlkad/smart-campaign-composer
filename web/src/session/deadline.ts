/** A computer that sleeps stops its timers, so the clock is read again this often. */
const longestDelayMs = 10_000

/** Calls back once when the time has come. */
export function createDeadline(onReached: () => void) {
  let timer: ReturnType<typeof setTimeout> | undefined

  function set(at: number) {
    clearTimeout(timer)
    const left = at - Date.now()
    if (left <= 0) {
      onReached()
    } else {
      timer = setTimeout(() => set(at), Math.min(left, longestDelayMs))
    }
  }

  function clear() {
    clearTimeout(timer)
  }

  return { set, clear }
}
