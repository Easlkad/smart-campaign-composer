<script setup lang="ts">
import { menu } from '../navigation/menu.ts'
import { currentRoute } from '../navigation/navigation.ts'
import { sectionOf, type Route } from '../navigation/routes.ts'
import AccountPanel from './AccountPanel.vue'
import AppBrand from './AppBrand.vue'
import AppLink from './AppLink.vue'

/** An open campaign belongs to the list, but is not the page that the link opens. */
function describeCurrent(to: Route): 'page' | 'true' | undefined {
  if (to.screen === currentRoute.value.screen) return 'page'
  return sectionOf(to) === sectionOf(currentRoute.value) ? 'true' : undefined
}
</script>

<template>
  <div class="sidebar">
    <AppBrand />
    <nav aria-label="Ana menü">
      <div v-for="(group, index) in menu" :key="index" class="group">
        <p v-if="group.title" class="title">{{ group.title }}</p>
        <AppLink v-for="{ to, label, icon } in group.items" :key="label" class="entry" :to="to" :aria-current="describeCurrent(to)">
          <component :is="icon" :size="18" aria-hidden="true" />
          {{ label }}
        </AppLink>
      </div>
    </nav>
    <AccountPanel class="account" />
  </div>
</template>

<style scoped src="./AppSidebar.css"></style>
