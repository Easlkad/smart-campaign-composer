<script setup lang="ts">
import { computed } from 'vue'

import { openRoute } from '../navigation/navigation.ts'
import { pathOf, type Route } from '../navigation/routes.ts'

const props = defineProps<{ to: Route }>()
const path = computed(() => pathOf(props.to))

function open(event: MouseEvent) {
  // The browser opens new tabs and windows itself.
  if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) {
    return
  }
  event.preventDefault()
  openRoute(props.to)
}
</script>

<template>
  <a :href="path" @click="open"><slot /></a>
</template>
