<script setup lang="ts">
import { computed, watchEffect } from 'vue'

import AppSidebar from './components/AppSidebar.vue'
import { currentRoute, currentVisit } from './navigation/navigation.ts'
import { screens } from './navigation/screens.ts'
import SignInScreen from './screens/SignInScreen.vue'
import UnreachableScreen from './screens/UnreachableScreen.vue'
import { session } from './session/session.ts'

const { state } = session

const screen = computed(() => screens[currentRoute.value.screen])
const parameters = computed(() => {
  const { screen: _, ...rest } = currentRoute.value
  return rest
})

const title = computed(() => {
  if (state.value === 'signed_out') return 'Giriş'
  return state.value === 'unreachable' ? 'Bağlantı kurulamadı' : screen.value.title
})

watchEffect(() => {
  document.title = `${title.value} · Smart Campaign Composer`
})

void session.load()
</script>

<template>
  <p v-if="state === 'loading'" class="loading" role="status">Yükleniyor…</p>
  <UnreachableScreen v-else-if="state === 'unreachable'" @retry="session.load" />
  <SignInScreen v-else-if="state === 'signed_out'" />
  <div v-else class="app">
    <AppSidebar />
    <component :is="screen.component" :key="currentVisit" :title="screen.title" v-bind="parameters" />
  </div>
</template>

<style scoped src="./App.css"></style>
