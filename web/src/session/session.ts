import { readonly, ref, shallowReadonly, shallowRef } from 'vue'

import { ApiError } from '../api/http.ts'
import { getSession, startSession } from '../api/session.ts'
import { dismissals } from '../notices/dismissals.ts'
import type { User } from './user.ts'

export type SessionState = 'loading' | 'unreachable' | 'signed_out' | 'signed_in'

/** Knows who uses the page. Nothing else of the application is shown before. */
export function createSession(forgetLastUser: () => void) {
  const state = ref<SessionState>('loading')
  const user = shallowRef<User>()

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
    // It may be somebody else than the last time in this browser.
    forgetLastUser()
    enter(started.user)
  }

  function enter(next: User) {
    user.value = next
    state.value = 'signed_in'
  }

  return { state: readonly(state), user: shallowReadonly(user), load, signIn }
}

export const session = createSession(() => dismissals.forgetAll())
