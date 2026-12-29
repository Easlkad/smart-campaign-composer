import type { Progress } from '../progress/progress.ts'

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
      watcher.onConnectionLost()
      // The browser would reconnect by itself, but always after the same time.
      source.close()
      clearTimeout(retryTimer)
      retryTimer = setTimeout(connect, withJitter(retryDelayMs))
    }
  }

  function stop() {
    clearTimeout(retryTimer)
    source.close()
  }

  connect()
  return stop
}

function withJitter(delayMs: number): number {
  return delayMs * (1 - retryJitter + 2 * retryJitter * Math.random())
}
