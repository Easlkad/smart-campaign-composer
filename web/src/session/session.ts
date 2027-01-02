import { readonly, ref, shallowReadonly, shallowRef } from 'vue'

import { ApiError, holdRequests, onNotAllowed, onSignedOut, releaseRequests } from '../api/http.ts'
import { endSession, getSession, startSession } from '../api/session.ts'
import { dismissals } from '../notices/dismissals.ts'
import { createDeadline } from './deadline.ts'
import { announceSession, type Announcement } from './otherTabs.ts'
import type { Session, User } from './user.ts'

/** Expired means that the page of the last user is still open below the form. */
export type SessionState = 'loading' | 'unreachable' | 'signed_out' | 'signed_in' | 'expired'

interface Surroundings {
  /** Removes what the browser keeps for the last user. */
  forgetLastUser: () => void
  /** Loads the page again, which throws away everything on it. */
  reload: () => void
  /** Tells the other tabs who has signed in, or that nobody is any more. */
  announce: (session: Announcement) => void
}

/** Knows who uses the page. Nothing else of the application is shown before. */
export function createSession({ forgetLastUser, reload, announce }: Surroundings) {
  const state = ref<SessionState>('loading')
  const user = shallowRef<User>()
  const deadline = createDeadline(confirmEnd)

  onSignedOut(expire)
  // The page believed that it was allowed, so the rights of the user have changed.
  onNotAllowed(check)

  async function load() {
    state.value = 'loading'
    try {
      enter(await getSession())
    } catch (reason) {
      // A form would be of no use while nobody can answer it.
      state.value = reason instanceof ApiError && reason.code === 'not_signed_in' ? 'signed_out' : 'unreachable'
    }
  }

  async function signIn(username: string, password: string) {
    const started = await startSession(username, password)
    if (started.user.username !== user.value?.username) {
      // It may also be somebody else than the last time in this browser.
      forgetLastUser()
    }
    announce(started)
    meet(started)
  }

  /** Fails when the server could not end the session, which then goes on. */
  async function signOut() {
    await endSession()
    forgetLastUser()
    announce(null)
    leave()
  }

  /** Asks again who is signed in, because another tab may have changed it. */
  async function check() {
    if (user.value === undefined) {
      return
    }
    try {
      meet(await getSession())
    } catch {
      // Without a session the listener above has been called. Without a connection nothing has changed.
    }
  }

  /** The session may have been used since the end was known, here or in another tab. */
  async function confirmEnd() {
    try {
      meet(await getSession())
    } catch {
      expire() // Also when nobody answers: what is on the page may be private.
    }
  }

  /** Another tab has learned something about the session. */
  function follow(current: Announcement) {
    if (current === null) {
      expire() // What was typed here stays for the same user.
    } else if (user.value === undefined) {
      void load()
    } else {
      meet(current)
    }
  }

  /** The page belongs to one user. Anybody else starts with a new one. */
  function meet(next: Session) {
    if (user.value !== undefined && user.value.username !== next.user.username) {
      leave()
    } else {
      enter(next)
    }
  }

  function enter(next: Session) {
    deadline.set(next.endsAt)
    user.value = next.user
    state.value = 'signed_in'
    releaseRequests()
  }

  /** Covers the page and holds its requests. */
  function expire() {
    if (state.value === 'signed_in') {
      deadline.clear()
      holdRequests()
      state.value = 'expired'
    }
  }

  function leave() {
    expire()
    reload()
  }

  return { state: readonly(state), user: shallowReadonly(user), load, signIn, signOut, check, follow }
}

export const session = createSession({
  forgetLastUser: () => dismissals.forgetAll(),
  reload: () => window.location.reload(),
  announce: announceSession,
})
