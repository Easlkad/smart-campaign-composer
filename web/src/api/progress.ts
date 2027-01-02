import type { Progress } from '../progress/progress.ts'
import { isSignedOut } from './session.ts'

const retryDelayMs = 3000
/** Spreads the panels over 1.5 to 4.5 seconds, so a restarted api is not met by all at once. */
const retryJitter = 0.5

export interface ProgressWatcher {
  onProgress: (progress: Progress) => void
  onConnectionLost: () => void
  /** Nothing follows after this. */
  onSignedOut: () => void
}

/** Follows a campaign until it has finished. Returns a function that stops it. */
export function watchProgress(campaignID: string, watcher: ProgressWatcher): () => void {
  let source: EventSource
  let retryTimer: ReturnType<typeof setTimeout> | undefined
  let stopped = false

  function connect() {
    source = new EventSource(`/api/campaigns/${encodeURIComponent(campaignID)}/progress`)
    source.addEventListener('progress', (event) => {
      const progress = JSON.parse(event.data) as Progress
      if (progress.finished) {
        // The server closes the stream now, and the browser would open it again.
        stop()
      }
      watcher.onProgress(progress)
    })
    source.onerror = () => {
      // The browser would reconnect by itself, but always after the same time.
      source.close()
      void reconnect()
    }
  }

  async function reconnect() {
    // An EventSource does not tell why it has failed.
    const signedOut = await isSignedOut()
    if (stopped) {
      return
    }
    if (signedOut) {
      watcher.onSignedOut()
      return
    }
    watcher.onConnectionLost()
    retryTimer = setTimeout(connect, withJitter(retryDelayMs))
  }

  function stop() {
    stopped = true
    clearTimeout(retryTimer)
    source.close()
  }

  connect()
  return stop
}

function withJitter(delayMs: number): number {
  return delayMs * (1 - retryJitter + 2 * retryJitter * Math.random())
}
