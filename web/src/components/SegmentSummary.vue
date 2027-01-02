<script setup lang="ts">
import { computed } from 'vue'

import type { SegmentProposal } from '../api/segments.ts'
import { nameLanguage, planLanguages } from '../segment/languages.ts'
import { selectsEveryoneByAccident } from '../segment/obstacle.ts'
import { groupsOf, selectsEveryone, type Rule } from '../segment/rule.ts'
import ConditionList from './ConditionList.vue'
import GapList from './GapList.vue'
import GroupList from './GroupList.vue'
import RuleEditor from './RuleEditor.vue'

const props = defineProps<{
  proposal: SegmentProposal
  editable: boolean
  editing: boolean
  applying: boolean
  editError: string
  /** The campaign waits for an approval, which another rule would take back. */
  requested: boolean
  /** How many customers each group of an "or" selects, once that is known. */
  groupSizes?: number[]
}>()
defineEmits<{ edit: []; apply: [rule: Rule]; cancel: [] }>()

const rule = computed(() => props.proposal.rule)
const groups = computed(() => groupsOf(rule.value))
const textLanguages = computed(() => planLanguages(props.proposal.audience, props.proposal.language).map(nameLanguage).join(', '))
</script>

<template>
  <section class="summary" aria-labelledby="segment-title">
    <header>
      <h2 id="segment-title">Hedef kitle</h2>
      <button v-if="!editing && editable" class="secondary" type="button" @click="$emit('edit')">Düzenle</button>
    </header>

    <div v-if="proposal.unsupported.length > 0" class="notice notice-warning" role="alert">
      <p><strong>Brief’in şu kısmı tam karşılanamadı:</strong></p>
      <GapList :gaps="proposal.unsupported" :rule="proposal.rule" />
      <p v-if="selectsEveryoneByAccident(proposal)">Bu yüzden yukarıdaki sayı tüm müşterileri gösteriyor. Brief’i değiştirin veya kuralı düzenleyin.</p>
    </div>

    <p v-if="editing && requested" class="notice notice-warning">Onay bekliyor. Değişikliği uygularsanız onay talebi düşer.</p>
    <RuleEditor
      v-if="editing"
      :rule="proposal.rule"
      :language="proposal.language"
      :audience="proposal.audience"
      :busy="applying"
      :error="editError"
      @apply="(rule) => $emit('apply', rule)"
      @cancel="$emit('cancel')"
    />
    <p v-else-if="selectsEveryone(rule)">Tüm müşteriler</p>
    <template v-else>
      <ConditionList v-if="rule.conditions.length > 0" :conditions="rule.conditions" />
      <template v-if="groups.length > 0">
        <p>{{ rule.conditions.length > 0 ? 've ayrıca şunlardan en az birine uyanlar:' : 'Şunlardan en az birine uyanlar:' }}</p>
        <GroupList :groups="groups" :sizes="groupSizes" />
        <p v-if="groupSizes" class="note">Bir kişi birden çok gruba uyabilir, bu yüzden toplam daha az olabilir.</p>
      </template>
    </template>

    <slot v-if="!editing" />
    <p v-if="!editing && textLanguages" class="note">
      Bu kitle için metin dilleri: {{ textLanguages }}. Ana dil, brief’in dilidir ({{ nameLanguage(proposal.language) }}).
    </p>
  </section>
</template>

<style scoped src="./SegmentSummary.css"></style>
