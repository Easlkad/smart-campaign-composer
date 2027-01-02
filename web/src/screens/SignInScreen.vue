<script setup lang="ts">
import { nextTick, onMounted, ref, useTemplateRef } from 'vue'

import EntryPage from '../components/EntryPage.vue'
import { formatDuration } from '../format.ts'
import { session } from '../session/session.ts'
import { useSignIn } from '../session/useSignIn.ts'
import type { User } from '../session/user.ts'

const props = defineProps<{
  /** Whose session has ended while the page was open. */
  lastUser?: User
}>()

/** The same limit as maxCredential in backend/internal/httpapi/session.go. */
const maxLength = 200

const { username, password, busy, error, secondsToWait, submit } = useSignIn(session.signIn, props.lastUser?.username)
/** Whether the username can be changed. */
const choosing = ref(props.lastUser === undefined)
const usernameInput = useTemplateRef('usernameInput')
const passwordInput = useTemplateRef('passwordInput')

onMounted(() => (choosing.value ? usernameInput : passwordInput).value?.focus())

async function chooseUser() {
  choosing.value = true
  username.value = ''
  await nextTick()
  usernameInput.value?.focus()
}

async function signIn() {
  await submit()
  if (error.value) {
    await nextTick()
    const next = username.value.trim() === '' ? usernameInput : passwordInput
    next.value?.focus()
  }
}
</script>

<template>
  <EntryPage :title="lastUser ? 'Yeniden giriş yapın' : 'Giriş yapın'">
    <p v-if="lastUser" class="notice notice-info">
      Oturumunuz sona erdi. {{ lastUser.name }} olarak girerseniz yazdıklarınız durur, kaldığınız yerden devam edersiniz.
    </p>
    <div v-if="secondsToWait > 0" class="notice notice-warning">
      <p role="alert">Bu kullanıcı adıyla çok fazla deneme yapıldı.</p>
      <!-- Outside the alert, or it would be read aloud every second. -->
      <p>{{ formatDuration(secondsToWait) }} sonra yeniden deneyebilirsiniz.</p>
    </div>
    <form class="form" novalidate @submit.prevent="signIn">
      <div class="field">
        <label for="username">Kullanıcı adı</label>
        <input
          id="username"
          ref="usernameInput"
          v-model="username"
          type="text"
          autocomplete="username"
          autocapitalize="none"
          spellcheck="false"
          :maxlength="maxLength"
          :readonly="!choosing"
          :aria-invalid="error !== ''"
          aria-describedby="sign-in-error"
        />
      </div>
      <div class="field">
        <label for="password">Parola</label>
        <input
          id="password"
          ref="passwordInput"
          v-model="password"
          type="password"
          autocomplete="current-password"
          :maxlength="maxLength"
          :aria-invalid="error !== ''"
          aria-describedby="sign-in-error"
        />
      </div>
      <p id="sign-in-error" class="error" role="alert">{{ error }}</p>
      <button type="submit" :disabled="busy || secondsToWait > 0">{{ busy ? 'Giriş yapılıyor…' : 'Giriş yap' }}</button>
    </form>
    <p v-if="lastUser" class="other">
      <button v-if="!choosing" class="switch" type="button" @click="chooseUser">Başka hesapla gir</button>
      Başka bir hesapla girilirse bu sayfadaki kaydedilmemiş iş silinir.
    </p>
  </EntryPage>
</template>

<style scoped src="./SignInScreen.css"></style>
