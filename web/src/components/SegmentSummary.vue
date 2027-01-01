<script setup lang="ts">
import { computed } from 'vue'

import type { SegmentProposal } from '../api/segments.ts'
import { formatNumber } from '../format.ts'
import { nameLanguage, planLanguages } from '../segment/languages.ts'
import { describeCondition } from '../segment/describeCondition.ts'
import { selectsEveryoneByAccident } from '../segment/obstacle.ts'
import type { Rule } from '../segment/rule.ts'
import GapList from './GapList.vue'
import RuleEditor from './RuleEditor.vue'

const props = defineProps<{
  proposal: SegmentProposal
  editable: boolean
  editing: boolean
  applying: boolean
  editError: string
}>()
defineEmits<{ edit: []; apply: [rule: Rule]; cancel: [] }>()

const conditions = computed(() => props.proposal.rule.conditions.map(describeCondition))
const textLanguages = computed(() => planLanguages(props.proposal.audience, props.proposal.language).map(nameLanguage).join(', '))
const selectsEveryone = computed(() => conditions.value.length === 0)
</script>

<template>
  <section class="card summary" aria-labelledby="segment-title">
    <header>
      <h2 id="segment-title">Hedef kitle</h2>
      <button v-if="!editing && editable" class="secondary" type="button" @click="$emit('edit')">Düzenle</button>
    </header>

    <div v-if="proposal.unsupported.length > 0" class="notice notice-warning" role="alert">
      <p><strong>Brief’in şu kısmı tam karşılanamadı:</strong></p>
      <GapList :gaps="proposal.unsupported" :rule="proposal.rule" />
      <p v-if="selectsEveryoneByAccident(proposal)">Bu yüzden aşağıdaki sayı tüm müşterileri gösteriyor. Brief’i değiştirin veya kuralı düzenleyin.</p>
    </div>

    <RuleEditor
      v-if="editing"
      :rule="proposal.rule"
      :busy="applying"
      :error="editError"
      @apply="(rule) => $emit('apply', rule)"
      @cancel="$emit('cancel')"
    />
    <p v-else-if="selectsEveryone">Tüm müşteriler</p>
    <dl v-else class="conditions">
      <div v-for="condition in conditions" :key="condition.label + condition.value" class="condition">
        <dt>{{ condition.label }}</dt>
        <dd>{{ condition.value }}</dd>
      </div>
    </dl>

    <dl v-if="!editing" class="audience">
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
    <p v-if="!editing && textLanguages" class="languages">
      Bu kitle için metin dilleri: {{ textLanguages }}. Ana dil, brief’in dilidir ({{ nameLanguage(proposal.language) }}).
    </p>
  </section>
</template>

<style scoped src="./SegmentSummary.css"></style>
