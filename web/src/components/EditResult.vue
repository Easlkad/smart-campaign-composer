<script setup lang="ts">
/** What came of the last instruction, next to where it was given. */
defineProps<{
  error: string
  outdated: boolean
  /** The version that the accepted proposal has become. */
  accepted?: number
}>()
defineEmits<{ reload: [] }>()
</script>

<template>
  <div v-if="error" class="notice notice-danger failed" role="alert">
    <p>{{ error }}</p>
    <button v-if="outdated" type="button" @click="$emit('reload')">Güncel halini aç</button>
  </div>
  <p v-else-if="accepted !== undefined" class="notice notice-info" role="status">
    Öneri kabul edildi ve sürüm {{ accepted }} olarak kaydedildi. Geri almak için “Geçmiş”ten önceki sürüme dönebilirsiniz.
  </p>
</template>

<style scoped>
.failed {
  display: grid;
  gap: var(--space-2);
  justify-items: start;
}
</style>
