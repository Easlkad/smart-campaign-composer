import type { Progress } from '../progress/progress.ts'

const retryDelayMs = 3000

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
      // The browser reconnects by itself, except after an error status such
      // as the one that nginx sends while the api restarts.
      if (source.readyState === EventSource.CLOSED) {
        retryTimer = setTimeout(connect, retryDelayMs)
      }
    }
  }

  function stop() {
    clearTimeout(retryTimer)
    source.close()
  }

  connect()
  return stop
}
