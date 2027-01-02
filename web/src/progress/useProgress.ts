import { onScopeDispose, ref, shallowRef } from 'vue'

import { onRequestsResumed } from '../api/http.ts'
import { watchProgress } from '../api/progress.ts'
import type { Progress } from './progress.ts'

/** Keeps the numbers of an approved campaign up to date while the tab is visible. */
export function useProgress(campaignID: string) {
  const progress = shallowRef<Progress>()
  const connectionLost = ref(false)
  let stop: (() => void) | undefined

  function start() {
    stop = watchProgress(campaignID, {
      onProgress: (latest) => {
        progress.value = latest
        connectionLost.value = false
      },
      onConnectionLost: () => {
        connectionLost.value = true
      },
    })
  }

  function pause() {
    stop?.()
    stop = undefined
  }

  // Browsers allow only about six connections to a site over HTTP/1.1, so
  // panels in hidden tabs would block the visible one.
  function followVisibility() {
    pause()
    if (!document.hidden && !progress.value?.finished) {
      start()
    }
  }

  document.addEventListener('visibilitychange', followVisibility)
  const stopResuming = onRequestsResumed(followVisibility)
  followVisibility()
  onScopeDispose(() => {
    stopResuming()
    document.removeEventListener('visibilitychange', followVisibility)
    pause()
  })

  return { progress, connectionLost }
}
