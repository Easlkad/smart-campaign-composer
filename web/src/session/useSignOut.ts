import { ref } from 'vue'

import { errorMessage } from '../api/errorMessage.ts'

interface OpenScreen {
  /** Asks about unfinished work. */
  mayLeave: () => boolean
  /** Waits for the last requests. Returns whether they have worked. */
  finish: () => Promise<boolean>
}

/** Signs out without losing an edit that is still on its way to the server. */
export function useSignOut(signOut: () => Promise<void>, screen: OpenScreen) {
  const busy = ref(false)
  const error = ref('')

  async function leave() {
    error.value = ''
    if (busy.value || !screen.mayLeave()) {
      return
    }
    busy.value = true
    try {
      if (await screen.finish()) {
        await signOut()
      } else {
        error.value = 'Son değişikliğiniz kaydedilemedi, bu yüzden çıkış yapılmadı.'
      }
    } catch (reason) {
      error.value = `Çıkış yapılamadı, oturumunuz hâlâ açık. ${errorMessage(reason)}`
    } finally {
      busy.value = false
    }
  }

  return { busy, error, leave }
}
