<script setup lang="ts">
import { computed, useTemplateRef, watch, watchEffect } from 'vue'

import AppSidebar from './components/AppSidebar.vue'
import { currentRoute, currentVisit } from './navigation/navigation.ts'
import { screens } from './navigation/screens.ts'
import SignInScreen from './screens/SignInScreen.vue'
import UnreachableScreen from './screens/UnreachableScreen.vue'
import { session } from './session/session.ts'
import { useReturningFocus } from './session/useReturningFocus.ts'
import { useSessionWatch } from './session/useSessionWatch.ts'

const { state } = session
const expired = computed(() => state.value === 'expired')
const open = computed(() => state.value === 'signed_in' || expired.value)

const screen = computed(() => screens[currentRoute.value.screen])
const parameters = computed(() => {
  const { screen: _, ...rest } = currentRoute.value
  return rest
})

const title = computed(() => {
  if (state.value === 'signed_out' || expired.value) return 'Giriş'
  return state.value === 'unreachable' ? 'Bağlantı kurulamadı' : screen.value.title
})

watchEffect(() => {
  document.title = `${title.value} · Smart Campaign Composer`
})

const app = useTemplateRef('app')

function focusTitle() {
  app.value?.querySelector('h1')?.focus({ preventScroll: true })
}

// The link that was followed is gone, or belongs to the menu above the new screen.
watch(currentVisit, focusTitle, { flush: 'post' })

void session.load()
useSessionWatch(session)
useReturningFocus(expired)
</script>

<template>
  <p v-if="state === 'loading'" class="loading" role="status">Yükleniyor…</p>
  <UnreachableScreen v-else-if="state === 'unreachable'" @retry="session.load" />
  <SignInScreen v-else-if="state === 'signed_out'" />
  <SignInScreen v-else-if="expired" class="cover" :lastUser="session.user.value" />
  <!-- It stays below the sign-in, so that nothing that was typed is lost. -->
  <div v-if="open" ref="app" class="app" :class="{ covered: expired }" :inert="expired">
    <!-- Following it would count as a visit, and start the screen afresh. -->
    <a class="skip" href="#title" @click.prevent="focusTitle">İçeriğe geç</a>
    <AppSidebar />
    <component :is="screen.component" :key="currentVisit" :title="screen.title" v-bind="parameters" />
  </div>
</template>

<style scoped src="./App.css"></style>
