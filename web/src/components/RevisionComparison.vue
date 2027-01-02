<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from 'vue'

import { formatMoment } from '../format.ts'
import { compareRevisions, type Difference } from '../history/compareRevisions.ts'
import type { Revision } from '../history/history.ts'
import type { Restoring } from '../history/restore.ts'
import type { LoadRevision } from '../history/useRevisions.ts'
import RestoreQuestion from './RestoreQuestion.vue'
import RevisionPanel from './RevisionPanel.vue'

const props = defineProps<{ before: number; after: number; currentVersion: number; load: LoadRevision; restore?: Restoring }>()

const kinds: Record<Difference['kind'], string> = { changed: 'Değişti', added: 'Eklendi', removed: 'Kaldırıldı' }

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
    <div ref="heads" class="versions">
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
      <section v-for="{ name, kind, before: old, after: now } in comparison.differences" :key="name" class="difference">
        <h3>
          {{ name }} <span class="kind">{{ kinds[kind] }}</span>
        </h3>
        <div class="side">
          <p class="label">Önce</p>
          <p v-if="kind === 'added'" class="missing">Yoktu</p>
          <p v-else class="text"><component :is="changed ? 'del' : 'span'" v-for="({ text, changed }, index) in old" :key="index">{{ text }}</component></p>
        </div>
        <div class="side">
          <p class="label">Sonra</p>
          <p v-if="kind === 'removed'" class="missing">Kaldırıldı</p>
          <p v-else class="text"><component :is="changed ? 'ins' : 'span'" v-for="({ text, changed }, index) in now" :key="index">{{ text }}</component></p>
        </div>
      </section>
      <p v-if="comparison.differences.length === 0" class="nothing">Hedef kitle ve metinler iki sürümde de aynı.</p>
      <p v-else-if="comparison.unchanged.length > 0" class="unchanged">Aynı kalan: {{ comparison.unchanged.join(' · ') }}</p>
    </template>
  </RevisionPanel>
</template>

<style scoped src="./RevisionComparison.css"></style>
