<script setup lang="ts">
import { computed } from 'vue'

import { useProgress } from '../progress/useProgress.ts'
import ChannelProgress from './ChannelProgress.vue'

/** The panel follows one campaign, so its parent sets the ID as the key. */
const props = defineProps<{ campaignID: string }>()

const { progress, connectionLost } = useProgress(props.campaignID)
const status = computed(() => {
  if (!progress.value) {
    return 'Durum yükleniyor…'
  }
  return progress.value.finished ? 'Gönderim tamamlandı.' : 'Gönderiliyor…'
})
</script>

<template>
  <section class="card panel" aria-labelledby="progress-title">
    <h2 id="progress-title">Gönderim durumu</h2>
    <p role="status">{{ status }}</p>
    <p v-if="connectionLost" class="notice notice-warning">
      Bağlantı koptu, yeniden bağlanılıyor. Gönderim bundan etkilenmez, sayılar eski olabilir.
    </p>
    <template v-if="progress">
      <ChannelProgress name="SMS" :channel="progress.sms" />
      <ChannelProgress name="Email" :channel="progress.email" />
    </template>
  </section>
</template>

<style scoped src="./ProgressPanel.css"></style>
