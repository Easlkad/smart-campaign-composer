import type { Session } from '../session/user.ts'
import { ApiError, getJSON, postJSON, sessionPath } from './http.ts'

// The session itself is a cookie that scripts cannot read. The browser sends it
// with every request.

/** Fails with not_signed_in when there is no session. */
export function getSession(): Promise<Session> {
  return getJSON(sessionPath)
}

export function startSession(username: string, password: string): Promise<Session> {
  return postJSON(sessionPath, { username, password })
}

/** When the server cannot answer, nobody has been signed out. */
export async function isSignedOut(): Promise<boolean> {
  try {
    await getSession()
    return false
  } catch (reason) {
    return reason instanceof ApiError && reason.code === 'not_signed_in'
  }
}
