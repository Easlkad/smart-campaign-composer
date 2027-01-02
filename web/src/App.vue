<script setup lang="ts">
import { computed, watchEffect } from 'vue'

import AppSidebar from './components/AppSidebar.vue'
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
</script>

<template>
  <div class="app">
    <AppSidebar />
    <component :is="screen.component" :key="currentVisit" :title="screen.title" v-bind="parameters" />
  </div>
</template>

<style scoped src="./App.css"></style>
