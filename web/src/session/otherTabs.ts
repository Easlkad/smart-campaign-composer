import type { Session } from './user.ts'

// All tabs share the cookie of the session, so what one of them learns about it
// is true for all.

/** Null means that somebody has signed out. */
export type Announcement = Session | null

const name = 'session'
let channel: BroadcastChannel | undefined

export function announceSession(session: Announcement) {
  getChannel().postMessage(session)
}

/** Returns a function that stops listening. */
export function onAnnouncedSession(listener: (session: Announcement) => void): () => void {
  const receive = (event: MessageEvent<Announcement>) => listener(event.data)
  getChannel().addEventListener('message', receive)
  return () => getChannel().removeEventListener('message', receive)
}

/** One channel for both, because a tab must not hear itself. */
function getChannel(): BroadcastChannel {
  channel ??= new BroadcastChannel(name)
  return channel
}
