<script setup lang="ts">
import { computed } from 'vue'

import type { Readiness } from '../campaign/readiness.ts'
import type { Campaign } from '../campaign/campaign.ts'
import { formatNumber } from '../format.ts'
import type { Audience } from '../segment/rule.ts'

const props = defineProps<{
  audience: Audience
  /** The approved campaign, undefined before the approval. */
  approved?: Campaign
  readiness: Readiness
}>()
defineEmits<{ approve: []; restart: [] }>()

const explanations: Record<Readiness, string> = {
  invalid: 'Onaylamak için metinlerdeki hataları düzeltin.',
  failed: 'Onaylamak için önce yukarıdaki sorunu çözün.',
  busy: 'Kaydediliyor…',
  ready: 'Kaydedildi. Onaydan sonra metinler değiştirilemez.',
}
const status = computed(() => explanations[props.readiness])
</script>

<template>
  <section class="card approval" aria-labelledby="approval-title">
    <template v-if="approved">
      <h2 id="approval-title">Kampanya onaylandı</h2>
      <p role="status">
        {{ formatNumber(approved.messages.sms) }} SMS ve {{ formatNumber(approved.messages.email) }} email kuyruğa alındı.
      </p>
      <button type="button" @click="$emit('restart')">Yeni kampanya oluştur</button>
    </template>

    <template v-else>
      <h2 id="approval-title">Onay</h2>
      <p>
        Yaklaşık <strong>{{ formatNumber(audience.sms) }} kişiye SMS</strong>,
        <strong>{{ formatNumber(audience.email) }} kişiye email</strong> gönderilecek. Kesin sayı onay anında belirlenir.
      </p>
      <p class="status" role="status">{{ status }}</p>
      <button type="button" :disabled="readiness !== 'ready'" @click="$emit('approve')">Onayla ve gönder</button>
    </template>
  </section>
</template>

<style scoped src="./ApprovalPanel.css"></style>
