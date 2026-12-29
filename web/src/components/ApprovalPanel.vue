<script setup lang="ts">
import { computed, ref, watch } from 'vue'

import type { Readiness } from '../campaign/readiness.ts'
import type { Campaign } from '../campaign/campaign.ts'
import { formatNumber } from '../format.ts'
import type { Audience, Gap, Rule } from '../segment/rule.ts'
import GapList from './GapList.vue'

const props = defineProps<{
  audience: Audience
  rule: Rule
  /** The parts of the brief that the marketer has to accept as missing. */
  gaps: Gap[]
  /** The approved campaign, undefined before the approval. */
  approved?: Campaign
  readiness: Readiness
}>()
defineEmits<{ approve: [gapsAccepted: boolean]; restart: [] }>()

const gapsAccepted = ref(false)
// What was accepted for the old rule says nothing about an edited one.
watch(() => props.gaps, () => (gapsAccepted.value = false))
const mustAccept = computed(() => props.gaps.length > 0 && !gapsAccepted.value)

const explanations: Record<Readiness, string> = {
  invalid: 'Onaylamak için metinlerdeki hataları düzeltin.',
  failed: 'Onaylamak için önce yukarıdaki sorunu çözün.',
  brief_changed: 'Brief değişti. Onaylamak için hedef kitleyi yeniden bulun veya önceki brief’e dönün.',
  editing: 'Onaylamak için hedef kitledeki değişikliği uygulayın veya vazgeçin.',
  busy: 'Kaydediliyor…',
  ready: 'Kaydedildi. Onaydan sonra hedef kitle ve metinler değiştirilemez.',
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
      <div v-if="gaps.length > 0" class="notice notice-warning gaps">
        <p>Brief’in şu kısmı kurala tam çevrilemedi:</p>
        <GapList :gaps="gaps" :rule="rule" />
        <label>
          <input v-model="gapsAccepted" type="checkbox" />
          Bunu gördüm, bu kitleye gönderilmesini kabul ediyorum.
        </label>
      </div>
      <p class="status" role="status">{{ status }}</p>
      <button type="button" :disabled="readiness !== 'ready' || mustAccept" @click="$emit('approve', gapsAccepted)">Onayla ve gönder</button>
    </template>
  </section>
</template>

<style scoped src="./ApprovalPanel.css"></style>
