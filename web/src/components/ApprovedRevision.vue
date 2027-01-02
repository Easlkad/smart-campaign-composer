<script setup lang="ts">
import { formatMoment } from '../format.ts'
import { describeRevision } from '../history/compareRevisions.ts'
import type { LoadRevision } from '../history/useRevisions.ts'
import RevisionPanel from './RevisionPanel.vue'

/** What the approver has said yes to. */
defineProps<{ version: number; load: LoadRevision }>()
</script>

<template>
  <RevisionPanel v-slot="{ revisions }" :versions="[version]" :load="load">
    <template v-for="revision in revisions" :key="revision.version">
      <p class="head">
        <strong>Onaylanan hali</strong>{{ ' ' }}
        <span class="version">Sürüm {{ revision.version }} · son değişiklik {{ formatMoment(revision.at) }}</span>
      </p>
      <dl>
        <div v-for="{ name, text } in describeRevision(revision)" :key="name">
          <dt>{{ name }}</dt>
          <dd>{{ text }}</dd>
        </div>
      </dl>
    </template>
  </RevisionPanel>
</template>

<style scoped src="./ApprovedRevision.css"></style>
