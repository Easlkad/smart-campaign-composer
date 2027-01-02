<script setup lang="ts">
import { menu } from '../navigation/menu.ts'
import { currentRoute } from '../navigation/navigation.ts'
import { sectionOf, type Route } from '../navigation/routes.ts'
import AppLink from './AppLink.vue'
import ThemePicker from './ThemePicker.vue'

/** An open campaign belongs to the list, but is not the page that the link opens. */
function describeCurrent(to: Route): 'page' | 'true' | undefined {
  if (to.screen === currentRoute.value.screen) return 'page'
  return sectionOf(to) === sectionOf(currentRoute.value) ? 'true' : undefined
}
</script>

<template>
  <div class="sidebar">
    <p class="brand">
      <svg class="mark" viewBox="0 0 32 32" aria-hidden="true">
        <rect width="32" height="32" rx="6" />
        <path d="M8 9h16v4H8zM8 15h11v3H8zM8 20h6v3H8z" />
      </svg>
      Campaign Composer
    </p>
    <nav aria-label="Ana menü">
      <div v-for="(group, index) in menu" :key="index" class="group">
        <p v-if="group.title" class="title">{{ group.title }}</p>
        <AppLink v-for="{ to, label, icon } in group.items" :key="label" class="entry" :to="to" :aria-current="describeCurrent(to)">
          <component :is="icon" :size="18" aria-hidden="true" />
          {{ label }}
        </AppLink>
      </div>
    </nav>
    <ThemePicker class="themes" />
  </div>
</template>

<style scoped src="./AppSidebar.css"></style>
