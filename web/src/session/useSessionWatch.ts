import { onScopeDispose } from 'vue'

import { onAnnouncedSession } from './otherTabs.ts'
import type { Session } from './user.ts'

interface Watched {
  check: () => void
  follow: (session: Session) => void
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
