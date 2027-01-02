import { onScopeDispose, ref, shallowRef } from 'vue'

import { watchProgress } from '../api/progress.ts'
import type { Progress } from './progress.ts'

/** Keeps the numbers of an approved campaign up to date while the tab is visible. */
export function useProgress(campaignID: string) {
  const progress = shallowRef<Progress>()
  const connectionLost = ref(false)
  /** The session has ended. The marketer decides when to go on. */
  const signedOut = ref(false)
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
      onSignedOut: () => {
        connectionLost.value = false
        signedOut.value = true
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
    if (!document.hidden && !progress.value?.finished && !signedOut.value) {
      start()
    }
  }

  function resume() {
    signedOut.value = false
    followVisibility()
  }

  document.addEventListener('visibilitychange', followVisibility)
  followVisibility()
  onScopeDispose(() => {
    document.removeEventListener('visibilitychange', followVisibility)
    pause()
  })

  return { progress, connectionLost, signedOut, resume }
}
