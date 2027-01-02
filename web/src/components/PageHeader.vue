<script setup lang="ts">
/** The title of a screen, with its most important action in the slot. */
defineProps<{ title: string }>()
</script>

<template>
  <header class="header">
    <h1 id="title" tabindex="-1">{{ title }}</h1>
    <slot />
  </header>
</template>

<style scoped src="./PageHeader.css"></style>
