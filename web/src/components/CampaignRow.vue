<script setup lang="ts">
import { computed } from 'vue'

import { stateOf, type CampaignState, type CampaignSummary } from '../campaign/summary.ts'
import { formatDateTime, formatNumber } from '../format.ts'
import AppLink from './AppLink.vue'

const props = defineProps<{ campaign: CampaignSummary }>()

const labels: Record<CampaignState, string> = {
  draft: 'Taslak',
  sending: 'Gönderiliyor',
  finished: 'Tamamlandı',
  stopping: 'Durduruluyor',
  stopped: 'Durduruldu',
}
const state = computed(() => stateOf(props.campaign))
</script>

<template>
  <AppLink class="card row" :to="{ screen: 'campaign', id: campaign.id }">
    <span class="brief">{{ campaign.brief }}</span>
    <span class="state" :class="state">{{ labels[state] }}</span>
    <span class="details">
      {{ formatDateTime(campaign.created_at) }}
      <template v-if="state !== 'draft'">
        · {{ formatNumber(campaign.sent) }} / {{ formatNumber(campaign.messages) }} mesaj gönderildi
      </template>
    </span>
  </AppLink>
</template>

<style scoped src="./CampaignRow.css"></style>
