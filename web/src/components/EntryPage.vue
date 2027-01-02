<script setup lang="ts">
import AppBrand from './AppBrand.vue'

/** What is shown instead of the application until somebody has signed in. */
defineProps<{ title: string }>()
</script>

<template>
  <main class="entry">
    <AppBrand />
    <h1>{{ title }}</h1>
    <slot />
  </main>
</template>

<style scoped src="./EntryPage.css"></style>
