import { ApiError } from './http.ts'

export interface ServerEvent {
  name: string
  data: string
}

/**
 * Reads server-sent events from a response. The browser's own EventSource
 * cannot be used, because it only sends GET requests.
 */
export async function* readEvents(body: ReadableStream<Uint8Array>): AsyncGenerator<ServerEvent> {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  let unread = ''
  try {
    while (true) {
      const { done, value } = await readChunk(reader)
      if (done) {
        return
      }
      // The network may cut an event, or even one letter, in two.
      unread += decoder.decode(value, { stream: true })
      const events = unread.split('\n\n')
      unread = events.pop() ?? ''
      yield* events.map(parseEvent)
    }
  } finally {
    // Stops the download when the caller has seen enough. A connection that
    // is already broken cannot be cancelled, which does not matter here.
    await reader.cancel().catch(() => {})
  }
}

async function readChunk(reader: ReadableStreamDefaultReader<Uint8Array>) {
  try {
    return await reader.read()
  } catch {
    throw new ApiError('interrupted')
  }
}

/** The api always sends one "event" line and one "data" line. */
function parseEvent(text: string): ServerEvent {
  const [eventLine = '', dataLine = ''] = text.split('\n')
  return { name: eventLine.slice('event: '.length), data: dataLine.slice('data: '.length) }
}
