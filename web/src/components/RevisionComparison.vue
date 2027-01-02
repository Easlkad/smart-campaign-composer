<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from 'vue'

import { formatMoment } from '../format.ts'
import { compareRevisions } from '../history/compareRevisions.ts'
import type { Revision } from '../history/history.ts'
import type { Restoring } from '../history/restore.ts'
import type { LoadRevision } from '../history/useRevisions.ts'
import DifferenceList from './DifferenceList.vue'
import RestoreQuestion from './RestoreQuestion.vue'
import RevisionPanel from './RevisionPanel.vue'

const props = defineProps<{ before: number; after: number; currentVersion: number; load: LoadRevision; restore?: Restoring }>()

/** The version that a person wants back. */
const chosen = ref<number>()

const heads = useTemplateRef('heads')

function compare([before, after]: Revision[]) {
  return before && after ? [compareRevisions(before, after)] : []
}

async function cancel() {
  const version = chosen.value
  chosen.value = undefined
  await nextTick()
  heads.value?.querySelector<HTMLElement>(`[data-version='${version}']`)?.focus({ preventScroll: true })
}
</script>

<template>
  <RevisionPanel v-slot="{ revisions }" :versions="[before, after]" :load="load">
    <div ref="heads" class="versions before-after">
      <div v-for="(revision, index) in revisions" :key="index" class="head">
        <p>
          <strong>{{ index === 0 ? 'Önce' : 'Sonra' }}</strong>{{ ' ' }}
          <span class="version">Sürüm {{ revision.version }} · {{ formatMoment(revision.at) }}{{ revision.version === currentVersion ? ' · şu anki' : '' }}</span>
        </p>
        <button
          v-if="restore && revision.version !== currentVersion"
          class="return"
          type="button"
          :data-version="revision.version"
          :aria-label="`Bu hale dön: sürüm ${revision.version}`"
          @click="chosen = revision.version"
        >
          Bu hale dön
        </button>
      </div>
    </div>
    <RestoreQuestion v-if="restore && chosen !== undefined" :key="chosen" :version="chosen" :restore="restore" @cancel="cancel" />
    <template v-for="comparison in compare(revisions)">
      <DifferenceList :differences="comparison.differences" />
      <p v-if="comparison.differences.length === 0" class="nothing">Hedef kitle ve metinler iki sürümde de aynı.</p>
      <p v-else-if="comparison.unchanged.length > 0" class="unchanged">Aynı kalan: {{ comparison.unchanged.join(' · ') }}</p>
    </template>
  </RevisionPanel>
</template>

<style scoped src="./RevisionComparison.css"></style>
