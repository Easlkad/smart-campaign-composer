import type { Progress } from '../progress/progress.ts'
import { isSignedOut } from './session.ts'

const retryDelayMs = 3000
/** Spreads the panels over 1.5 to 4.5 seconds, so a restarted api is not met by all at once. */
const retryJitter = 0.5

export interface ProgressWatcher {
  onProgress: (progress: Progress) => void
  onConnectionLost: () => void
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
      const refused = source.readyState === EventSource.CLOSED
      // The browser would reconnect by itself, but always after the same time.
      source.close()
      void reconnect(refused)
    }
  }

  async function reconnect(refused: boolean) {
    // An EventSource does not tell why it was refused. The question makes the
    // session last longer, so a lost connection is no reason to ask it.
    const signedOut = refused && (await isSignedOut())
    if (stopped || signedOut) {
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
