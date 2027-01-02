<script setup lang="ts">
import { finishScreen, mayLeaveScreen } from '../navigation/navigation.ts'
import { initialsOf, roleNames } from '../session/describeUser.ts'
import { session } from '../session/session.ts'
import { useSignOut } from '../session/useSignOut.ts'
import ThemePicker from './ThemePicker.vue'

const { user } = session
const { busy, error, leave } = useSignOut(session.signOut, { mayLeave: mayLeaveScreen, finish: finishScreen })
</script>

<template>
  <div v-if="user">
    <!-- Only narrow pages have this button. On wide ones the panel is always open. -->
    <button class="opener" type="button" popovertarget="account" :aria-label="`Hesap: ${user.name}`">{{ initialsOf(user) }}</button>
    <section id="account" class="panel" popover aria-label="Hesap">
      <div class="user">
        <div>
          <p class="name">{{ user.name }}</p>
          <p class="role">{{ roleNames[user.role] }}</p>
        </div>
        <button class="leave" type="button" :disabled="busy" @click="leave">{{ busy ? 'Çıkılıyor…' : 'Çıkış' }}</button>
      </div>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <ThemePicker />
    </section>
  </div>
</template>

<style scoped src="./AccountPanel.css"></style>
