<script setup lang="ts">
defineProps<{
  message: string
  /** The campaign was changed somewhere else, so trying again cannot help. */
  outdated: boolean
}>()
defineEmits<{ retry: []; reload: [] }>()
</script>

<template>
  <div class="notice notice-danger save-error" role="alert">
    <p>{{ message }}</p>
    <button v-if="outdated" type="button" @click="$emit('reload')">Güncel halini aç</button>
    <button v-else type="button" @click="$emit('retry')">Yeniden dene</button>
  </div>
</template>

<style scoped src="./SaveError.css"></style>
