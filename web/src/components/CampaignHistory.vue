<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from 'vue'

import type { Campaign } from '../campaign/campaign.ts'
import type { Restoring } from '../history/restore.ts'
import { keyOf, useHistory } from '../history/useHistory.ts'
import { createRevisions } from '../history/useRevisions.ts'
import HistoryLine from './HistoryLine.vue'

/** The list follows one campaign, so its parent sets the ID as the key. */
const props = defineProps<{ campaign: Campaign; restore?: Restoring }>()

const everySave = ref(false)
const { shown, error, loading, loadOlder, retry } = useHistory(props.campaign.id, () => !everySave.value, () => props.campaign)

const loadRevision = createRevisions(props.campaign.id)

const list = useTemplateRef('list')

/** The button may go away with the answer. Whoever has pressed it goes on at the first line that is new. */
async function press(load: () => Promise<void>) {
  const before = shown.value?.events.length ?? 0
  const button = document.activeElement
  await load()
  await nextTick()
  if (button?.isConnected === false && document.activeElement === document.body) {
    const next = list.value?.children[before]
    if (next instanceof HTMLElement) next.focus({ preventScroll: true })
  }
}
</script>

<template>
  <section class="history" aria-labelledby="history-title" :aria-busy="loading">
    <div class="top">
      <h2 id="history-title">Geçmiş</h2>
      <label class="choice"><input v-model="everySave" type="checkbox" /> Her kaydı ayrı göster</label>
    </div>
    <ol v-if="shown" ref="list" :class="{ outdated: shown.grouped === everySave }">
      <HistoryLine
        v-for="event in shown.events"
        :key="keyOf(event, shown.grouped)"
        tabindex="-1"
        :event="event"
        :testing="campaign.angle_b !== ''"
        :currentVersion="campaign.version"
        :loadRevision="loadRevision"
        :restore="restore"
      />
    </ol>
    <p v-else-if="loading" class="bottom" role="status">Geçmiş yükleniyor…</p>
    <div v-if="error" class="bottom">
      <p class="notice notice-danger" role="alert">Geçmiş yüklenemedi. {{ error }}</p>
      <button class="secondary" type="button" @click="press(retry)">Yeniden dene</button>
    </div>
    <div v-else-if="shown?.next_cursor" class="bottom">
      <button class="secondary" type="button" :aria-disabled="loading" @click="press(loadOlder)">Daha eskileri göster</button>
    </div>
  </section>
</template>

<style scoped src="./CampaignHistory.css"></style>
