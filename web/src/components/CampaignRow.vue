<script setup lang="ts">
import { computed } from 'vue'

import { stateOf, type CampaignState, type CampaignSummary } from '../campaign/summary.ts'
import { formatDateTime, formatNumber } from '../format.ts'
import AppLink from './AppLink.vue'

const props = defineProps<{ campaign: CampaignSummary }>()

const labels: Record<CampaignState, string> = {
  draft: 'Taslak',
  declined: 'Reddedildi',
  scheduled: 'Zamanlandı',
  cancelled: 'İptal edildi',
  sending: 'Gönderiliyor',
  finished: 'Tamamlandı',
  stopping: 'Durduruluyor',
  stopped: 'Durduruldu',
}
const state = computed(() => stateOf(props.campaign))
const label = computed(() =>
  state.value === 'scheduled' ? `${labels.scheduled}: ${formatDateTime(props.campaign.scheduled_at!)}` : labels[state.value],
)
</script>

<template>
  <AppLink class="card row" :to="{ screen: 'campaign', id: campaign.id }">
    <span class="brief">{{ campaign.brief }}</span>
    <span class="state" :class="state">{{ label }}</span>
    <span class="details">
      {{ formatDateTime(campaign.created_at) }}
      <template v-if="state === 'scheduled'">· {{ formatNumber(campaign.messages) }} mesaj planlandı</template>
      <template v-else-if="state !== 'draft' && state !== 'declined'">
        · {{ formatNumber(campaign.sent) }} / {{ formatNumber(campaign.messages) }} mesaj gönderildi
      </template>
    </span>
  </AppLink>
</template>

<style scoped src="./CampaignRow.css"></style>
