<script setup lang="ts">
import { Ban, CircleCheck, CircleDashed, CirclePause, CircleStop, CircleX, Clock, Send, UserCheck } from '@lucide/vue'
import type { Component } from 'vue'

import type { CampaignState } from '../campaign/summary.ts'

defineProps<{ state: CampaignState }>()

const looks: Record<CampaignState, { label: string; icon: Component }> = {
  draft: { label: 'Taslak', icon: CircleDashed },
  requested: { label: 'Onay bekliyor', icon: UserCheck },
  declined: { label: 'Reddedildi', icon: Ban },
  scheduled: { label: 'Zamanlandı', icon: Clock },
  cancelled: { label: 'İptal edildi', icon: CircleX },
  sending: { label: 'Gönderiliyor', icon: Send },
  finished: { label: 'Tamamlandı', icon: CircleCheck },
  stopping: { label: 'Durduruluyor', icon: CirclePause },
  stopped: { label: 'Durduruldu', icon: CircleStop },
}
</script>

<template>
  <span class="state" :class="state">
    <component :is="looks[state].icon" class="icon" :size="16" aria-hidden="true" />
    {{ looks[state].label }}
  </span>
</template>

<style scoped src="./CampaignStateLabel.css"></style>
