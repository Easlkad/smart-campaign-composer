import { computed, onScopeDispose, ref } from 'vue'

import { errorMessage } from '../api/errorMessage.ts'
import { ApiError } from '../api/http.ts'

/** The form in which somebody signs in. */
export function useSignIn(signIn: (username: string, password: string) => Promise<void>, lastUsername = '') {
  const username = ref(lastUsername)
  const password = ref('')
  const busy = ref(false)
  const error = ref('')

  /** After too many attempts the server refuses one username for a while. */
  const pause = ref<{ username: string; until: number }>()
  const now = ref(Date.now())
  let clock: ReturnType<typeof setInterval> | undefined
  /** Zero when the username of the form may be tried. */
  const secondsToWait = computed(() =>
    pause.value?.username === normalize(username.value) ? Math.max(0, Math.ceil((pause.value.until - now.value) / 1000)) : 0,
  )

  async function submit() {
    if (busy.value || secondsToWait.value > 0) {
      return
    }
    if (username.value.trim() === '' || password.value === '') {
      error.value = 'Kullanıcı adınızı ve parolanızı yazın.'
      return
    }
    busy.value = true
    error.value = ''
    try {
      await signIn(username.value, password.value)
    } catch (reason) {
      explain(reason)
    } finally {
      busy.value = false
    }
  }

  function explain(reason: unknown) {
    const { code, details } = reason instanceof ApiError ? reason : new ApiError('')
    switch (code) {
      case 'too_many_attempts':
        startPause((details as { retry_in_seconds: number }).retry_in_seconds)
        return
      case 'invalid_request':
        error.value = 'Kullanıcı adı veya parola çok uzun.'
        return
      case 'wrong_credentials':
        password.value = ''
    }
    error.value = errorMessage(reason)
  }

  function startPause(seconds: number) {
    now.value = Date.now()
    pause.value = { username: normalize(username.value), until: now.value + seconds * 1000 }
    clearInterval(clock)
    clock = setInterval(tick, 1000)
  }

  function tick() {
    now.value = Date.now()
    if (pause.value && now.value >= pause.value.until) {
      clearInterval(clock)
      pause.value = undefined
    }
  }

  onScopeDispose(() => clearInterval(clock))

  return { username, password, busy, error, secondsToWait, submit }
}

/** The server takes these for the same name. */
function normalize(username: string): string {
  return username.trim().toLowerCase()
}
