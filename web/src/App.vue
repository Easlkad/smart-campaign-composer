<script setup lang="ts">
import { computed, watchEffect } from 'vue'

import AppLink from './components/AppLink.vue'
import { currentRoute, currentVisit } from './navigation/navigation.ts'
import { screens } from './navigation/screens.ts'

const screen = computed(() => screens[currentRoute.value.screen])
const parameters = computed(() => {
  const { screen: _, ...rest } = currentRoute.value
  return rest
})

watchEffect(() => {
  document.title = `${screen.value.title} · Smart Campaign Composer`
})

function currentPage(name: string) {
  return currentRoute.value.screen === name ? 'page' : undefined
}
</script>

<template>
  <div class="page">
    <nav class="navigation" aria-label="Ana menü">
      <AppLink :to="{ screen: 'compose' }" :aria-current="currentPage('compose')">Yeni kampanya</AppLink>
      <AppLink :to="{ screen: 'campaigns' }" :aria-current="currentPage('campaigns')">Kampanyalar</AppLink>
    </nav>
    <component :is="screen.component" :key="currentVisit" v-bind="parameters" />
  </div>
</template>

<style scoped src="./App.css"></style>
