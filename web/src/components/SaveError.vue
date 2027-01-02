<script setup lang="ts">
defineProps<{
  message: string
  /** The campaign was changed somewhere else, so trying again cannot help. */
  outdated: boolean
  /** Trying again ends a request for approval, so the edit can be given up instead. */
  endsRequest: boolean
}>()
defineEmits<{ retry: []; reload: [] }>()
</script>

<template>
  <div class="notice notice-danger save-error" role="alert">
    <p>{{ message }}</p>
    <button v-if="outdated" type="button" @click="$emit('reload')">Güncel halini aç</button>
    <div v-else-if="endsRequest" class="buttons">
      <button type="button" @click="$emit('retry')">Yine de kaydet</button>
      <button class="secondary" type="button" @click="$emit('reload')">Değişikliğimden vazgeç</button>
    </div>
    <button v-else type="button" @click="$emit('retry')">Yeniden dene</button>
  </div>
</template>

<style scoped src="./SaveError.css"></style>
