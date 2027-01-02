import type { Session } from '../session/user.ts'
import { getJSON, postJSON } from './http.ts'

// The session itself is a cookie that scripts cannot read. The browser sends it
// with every request.

/** Fails with not_signed_in when there is no session. */
export function getSession(): Promise<Session> {
  return getJSON('/session')
}

export function startSession(username: string, password: string): Promise<Session> {
  return postJSON('/session', { username, password })
}
