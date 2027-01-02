<script setup lang="ts">
import { nextTick, useTemplateRef } from 'vue'

import type { Revision } from '../history/history.ts'
import { useRevisions, type LoadRevision } from '../history/useRevisions.ts'

/** The place below a line of the history that shows old versions, once they are loaded. */
const props = defineProps<{ versions: number[]; load: LoadRevision }>()
defineSlots<{ default(props: { revisions: Revision[] }): unknown }>()

const { revisions, error, retry } = useRevisions(props.load, () => props.versions)
const area = useTemplateRef('area')

async function tryAgain() {
  await retry()
  await nextTick()
  if (!error.value) area.value?.focus({ preventScroll: true }) // The button is gone.
}
</script>

<template>
  <div ref="area" class="panel" tabindex="-1">
    <div v-if="error" class="failure">
      <p class="notice notice-danger" role="alert">Sürüm yüklenemedi. {{ error }}</p>
      <button class="secondary" type="button" @click="tryAgain">Yeniden dene</button>
    </div>
    <p v-else-if="!revisions" role="status">Yükleniyor…</p>
    <slot v-else :revisions="revisions" />
  </div>
</template>

<style scoped src="./RevisionPanel.css"></style>
