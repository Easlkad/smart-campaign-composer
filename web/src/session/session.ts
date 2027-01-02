import { readonly, ref, shallowReadonly, shallowRef } from 'vue'

import { ApiError, holdRequests, onSignedOut, releaseRequests } from '../api/http.ts'
import { getSession, startSession } from '../api/session.ts'
import { dismissals } from '../notices/dismissals.ts'
import { announceUser } from './otherTabs.ts'
import type { User } from './user.ts'

/** Expired means that the page of the last user is still open below the form. */
export type SessionState = 'loading' | 'unreachable' | 'signed_out' | 'signed_in' | 'expired'

interface Surroundings {
  /** Removes what the browser keeps for the last user. */
  forgetLastUser: () => void
  /** Loads the page again, which throws away everything on it. */
  reload: () => void
  /** Tells the other tabs who has signed in. */
  announce: (username: string) => void
}

/** Knows who uses the page. Nothing else of the application is shown before. */
export function createSession({ forgetLastUser, reload, announce }: Surroundings) {
  const state = ref<SessionState>('loading')
  const user = shallowRef<User>()

  onSignedOut(() => {
    if (state.value === 'signed_in') {
      expire()
    }
  })

  async function load() {
    state.value = 'loading'
    try {
      enter((await getSession()).user)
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
    announce(started.user.username)
    meet(started.user)
  }

  /** Asks again who is signed in, because another tab may have changed it. */
  async function check() {
    if (user.value === undefined) {
      return
    }
    try {
      meet((await getSession()).user)
    } catch {
      // Without a session the listener above has been called. Without a connection nothing has changed.
    }
  }

  /** Another tab says who has signed in there. */
  function follow(username: string) {
    if (user.value !== undefined && user.value.username !== username) {
      leave()
    } else if (state.value !== 'signed_in') {
      void (user.value === undefined ? load() : check())
    }
  }

  /** The page belongs to one user. Anybody else starts with a new one. */
  function meet(next: User) {
    if (user.value !== undefined && user.value.username !== next.username) {
      leave()
    } else {
      enter(next)
    }
  }

  function enter(next: User) {
    releaseRequests()
    user.value = next
    state.value = 'signed_in'
  }

  function expire() {
    holdRequests()
    state.value = 'expired'
  }

  function leave() {
    // Covers the page and holds its requests until it is gone.
    expire()
    reload()
  }

  return { state: readonly(state), user: shallowReadonly(user), load, signIn, check, follow }
}

export const session = createSession({
  forgetLastUser: () => dismissals.forgetAll(),
  reload: () => window.location.reload(),
  announce: announceUser,
})
