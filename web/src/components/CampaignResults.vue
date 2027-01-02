<script setup lang="ts">
import { ChevronLeft, ChevronRight } from '@lucide/vue'
import { nextTick, useTemplateRef } from 'vue'

import type { CampaignPage } from '../api/campaigns.ts'
import { formatNumber } from '../format.ts'
import AppLink from './AppLink.vue'
import CampaignTable from './CampaignTable.vue'

defineProps<{ page: CampaignPage; busy: boolean }>()
const emit = defineEmits<{ turn: [cursor: string] }>()

const top = useTemplateRef('top')

async function turn(cursor: string | null) {
  if (cursor === null) return
  emit('turn', cursor)
  await nextTick()
  top.value?.scrollIntoView()
  top.value?.querySelector('h2')?.focus({ preventScroll: true }) // The button waits for the answer.
}
</script>

<template>
  <div ref="top">
    <CampaignTable :title="`${formatNumber(page.total)} kampanya`" :campaigns="page.campaigns" />
    <div class="footer">
      <nav v-if="page.previous_cursor || page.next_cursor" class="pages" aria-label="Sayfalar">
        <button class="secondary" type="button" :disabled="busy || !page.previous_cursor" @click="turn(page.previous_cursor)">
          <ChevronLeft :size="16" aria-hidden="true" />
          Önceki
        </button>
        <button class="secondary" type="button" :disabled="busy || !page.next_cursor" @click="turn(page.next_cursor)">
          Sonraki
          <ChevronRight :size="16" aria-hidden="true" />
        </button>
      </nav>
      <AppLink class="standalone" :to="{ screen: 'campaigns' }">Gruplara dön</AppLink>
    </div>
  </div>
</template>

<style scoped src="./CampaignResults.css"></style>
