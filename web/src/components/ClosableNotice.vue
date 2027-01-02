<script setup lang="ts">
import { X } from '@lucide/vue'
import { onUnmounted, watch } from 'vue'

import { dismissals } from '../notices/dismissals.ts'

// For notices that only inform, which is why they are quieter than others. One
// that blocks the approval or needs a decision must never be closable.
const props = defineProps<{
  /** See noticeId.ts. */
  id: string
  tone: 'attention' | 'info'
}>()

const { present, isDismissed, dismiss } = dismissals
const self = Symbol()
watch(() => props.id, (id) => present.set(self, id), { immediate: true })
onUnmounted(() => present.delete(self))
</script>

<template>
  <div v-if="!isDismissed(id)" class="notice closable" :class="tone === 'info' ? 'notice-info' : 'notice-warning'">
    <div><slot /></div>
    <button class="close" type="button" aria-label="Bu uyarıyı gizle" title="Gizle" @click="dismiss(id)">
      <X class="icon" :size="16" aria-hidden="true" />
    </button>
  </div>
</template>

<style scoped src="./ClosableNotice.css"></style>
