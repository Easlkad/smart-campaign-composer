<script setup lang="ts">
import { computed } from 'vue'

import type { SegmentProposal } from '../api/segments.ts'
import { formatNumber } from '../format.ts'
import { describeCondition } from '../segment/describeCondition.ts'

const props = defineProps<{ proposal: SegmentProposal }>()

const conditions = computed(() => props.proposal.rule.conditions.map(describeCondition))
const selectsEveryone = computed(() => conditions.value.length === 0)
</script>

<template>
  <section class="card summary" aria-labelledby="segment-title">
    <h2 id="segment-title">Hedef kitle</h2>

    <div v-if="proposal.unsupported.length > 0" class="notice notice-warning" role="alert">
      <p><strong>Brief’in şu kısmı kurala çevrilemedi:</strong></p>
      <ul class="unsupported">
        <li v-for="part in proposal.unsupported" :key="part">{{ part }}</li>
      </ul>
      <p v-if="selectsEveryone">Bu yüzden aşağıdaki sayı tüm müşterileri gösteriyor. Brief’i değiştirip yeniden deneyin.</p>
      <p v-else>Aşağıdaki kitle bu kısmı hesaba katmıyor.</p>
    </div>

    <p v-if="selectsEveryone">Tüm müşteriler</p>
    <dl v-else class="conditions">
      <div v-for="condition in conditions" :key="condition.label + condition.value" class="condition">
        <dt>{{ condition.label }}</dt>
        <dd>{{ condition.value }}</dd>
      </div>
    </dl>

    <dl class="audience">
      <div>
        <dt>Kişi</dt>
        <dd>{{ formatNumber(proposal.audience.total) }}</dd>
      </div>
      <div>
        <dt>SMS izni olan</dt>
        <dd>{{ formatNumber(proposal.audience.sms) }}</dd>
      </div>
      <div>
        <dt>Email izni olan</dt>
        <dd>{{ formatNumber(proposal.audience.email) }}</dd>
      </div>
    </dl>
  </section>
</template>

<style scoped src="./SegmentSummary.css"></style>
