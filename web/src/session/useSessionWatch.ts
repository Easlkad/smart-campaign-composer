import { onScopeDispose } from 'vue'

import { onAnnouncedSession, type Announcement } from './otherTabs.ts'

interface Watched {
  check: () => void
  follow: (session: Announcement) => void
}

/** Notices what happens to the session outside this tab. */
export function useSessionWatch({ check, follow }: Watched) {
  function checkWhenVisible() {
    if (!document.hidden) {
      check()
    }
  }

  const stopListening = onAnnouncedSession(follow)
  document.addEventListener('visibilitychange', checkWhenVisible)
  onScopeDispose(() => {
    stopListening()
    document.removeEventListener('visibilitychange', checkWhenVisible)
  })
}
