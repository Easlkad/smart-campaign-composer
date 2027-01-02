import type { Session } from './user.ts'

// All tabs share the cookie of the session, so what one of them learns about it
// is true for all.

const name = 'session'
let channel: BroadcastChannel | undefined

export function announceSession({ user, endsAt }: Session) {
  // A copy, because the channel cannot send the objects of Vue.
  getChannel().postMessage({ user: { ...user }, endsAt } satisfies Session)
}

/** Returns a function that stops listening. */
export function onAnnouncedSession(listener: (session: Session) => void): () => void {
  const receive = (event: MessageEvent<Session>) => listener(event.data)
  getChannel().addEventListener('message', receive)
  return () => getChannel().removeEventListener('message', receive)
}

/** One channel for both, because a tab must not hear itself. */
function getChannel(): BroadcastChannel {
  channel ??= new BroadcastChannel(name)
  return channel
}
