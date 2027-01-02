<script setup lang="ts">
import { computed, watch } from 'vue'

import type { Campaign } from '../campaign/campaign.ts'
import { useVariantCounts } from '../content/useVariantCounts.ts'
import { formatNumber } from '../format.ts'
import { nameLanguage } from '../segment/languages.ts'
import { useStop } from '../campaign/useStop.ts'
import { askToStop, describeStatus } from '../progress/describeStatus.ts'
import type { Progress } from '../progress/progress.ts'
import { useProgress } from '../progress/useProgress.ts'
import { describeVariants } from '../progress/describeVariants.ts'
import ChannelProgress from './ChannelProgress.vue'
import VariantTable from './VariantTable.vue'

/** The panel follows one campaign, so its parent sets the ID as the key. */
const props = defineProps<{ campaign: Campaign }>()
const emit = defineEmits<{ progress: [progress: Progress]; stopped: [campaign: Campaign] }>()

const { progress, connectionLost } = useProgress(props.campaign.id)
watch(progress, (latest) => latest && emit('progress', latest))
const { stopping, error, stop } = useStop(props.campaign.id, (campaign) => emit('stopped', campaign))
// Somebody else may stop the campaign too, which only the numbers tell.
const stopped = computed(() => props.campaign.stopped_at !== null || progress.value?.stopped === true)
const { counts } = useVariantCounts(() => props.campaign)
const variantRows = computed(() => describeVariants(progress.value, counts.value))
const status = computed(() => describeStatus(props.campaign, progress.value, stopped.value))

function confirmStop() {
  if (progress.value && window.confirm(askToStop(props.campaign, progress.value))) {
    stop()
  }
}
</script>

<template>
  <section class="panel" aria-labelledby="progress-title">
    <h2 id="progress-title" tabindex="-1">Gönderim durumu</h2>
    <p role="status">{{ status }}</p>
    <p class="queued">
      Onayda {{ formatNumber(campaign.messages.sms) }} SMS ve {{ formatNumber(campaign.messages.email) }} email kuyruğa alındı.
      <template v-if="campaign.fallbacks_accepted.length > 0">
        Kendi dilinde metni olmayanlar ({{ campaign.fallbacks_accepted.map(nameLanguage).join(', ') }}) ana dildeki metni alır.
      </template>
    </p>
    <p v-if="connectionLost" class="notice notice-warning">
      Bağlantı koptu, yeniden bağlanılıyor. Gönderim bundan etkilenmez, sayılar eski olabilir.
    </p>
    <template v-if="progress?.started">
      <ChannelProgress name="SMS" :channel="progress.sms" :stopped="stopped" />
      <ChannelProgress name="Email" :channel="progress.email" :stopped="stopped" />
    </template>
    <VariantTable
      v-if="campaign.angle_b !== ''"
      caption="A/B testi: gönderilen / toplam mesaj"
      :angle="campaign.angle_b"
      :rows="variantRows"
    />
    <p v-if="error" class="notice notice-danger" role="alert">İşlem yapılamadı. {{ error }}</p>
    <button v-if="progress && !progress.finished && !stopped" class="secondary stop" type="button" :disabled="stopping" @click="confirmStop">
      {{ progress.started ? 'Kampanyayı durdur' : 'Kampanyayı iptal et' }}
    </button>
  </section>
</template>

<style scoped src="./ProgressPanel.css"></style>
