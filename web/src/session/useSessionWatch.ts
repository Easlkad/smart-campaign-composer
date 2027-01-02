import { onScopeDispose } from 'vue'

import { onAnnouncedUser } from './otherTabs.ts'

interface Watched {
  check: () => void
  follow: (username: string) => void
}

/**
 * Notices what happens to the session outside this tab. There is no timer,
 * because every question makes the session last longer.
 */
export function useSessionWatch({ check, follow }: Watched) {
  function checkWhenVisible() {
    if (!document.hidden) {
      check()
    }
  }

  const stopListening = onAnnouncedUser(follow)
  document.addEventListener('visibilitychange', checkWhenVisible)
  onScopeDispose(() => {
    stopListening()
    document.removeEventListener('visibilitychange', checkWhenVisible)
  })
}
