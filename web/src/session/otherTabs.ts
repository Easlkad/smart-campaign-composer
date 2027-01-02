// All tabs share the cookie of the session, so signing in changes it for all.

const name = 'session'
let channel: BroadcastChannel | undefined

export function announceUser(username: string) {
  getChannel().postMessage(username)
}

/** Returns a function that stops listening. */
export function onAnnouncedUser(listener: (username: string) => void): () => void {
  const receive = (event: MessageEvent<string>) => listener(event.data)
  getChannel().addEventListener('message', receive)
  return () => getChannel().removeEventListener('message', receive)
}

/** One channel for both, because a tab must not hear itself. */
function getChannel(): BroadcastChannel {
  channel ??= new BroadcastChannel(name)
  return channel
}
