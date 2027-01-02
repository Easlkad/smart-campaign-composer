import type { Session, User } from '../session/user.ts'
import { ApiError, deleteAt, get, post, sessionPath } from './http.ts'

// The session itself is a cookie that scripts cannot read. The browser sends it
// with every request.

/** Fails with not_signed_in when there is no session. Asking does not make it last longer. */
export async function getSession(): Promise<Session> {
  return readSession(await get(sessionPath))
}

export async function startSession(username: string, password: string): Promise<Session> {
  return readSession(await post(sessionPath, { username, password }))
}

/** Only the server can do this, because the cookie is out of reach here. */
export function endSession(): Promise<void> {
  return deleteAt(sessionPath)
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

async function readSession(response: Response): Promise<Session> {
  const { user, expires_at } = (await response.json()) as { user: User; expires_at: string }
  // The clock of this computer may be wrong, so only the time that is left counts.
  const serverTime = Date.parse(response.headers.get('date') ?? '') || Date.now()
  return { user, endsAt: Date.now() + Date.parse(expires_at) - serverTime }
}
