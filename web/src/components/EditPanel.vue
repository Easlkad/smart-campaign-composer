<script setup lang="ts">
import { computed } from 'vue'

import type { Draft } from '../campaign/campaign.ts'
import { fieldLabels } from '../content/content.ts'
import { nameText } from '../content/nameText.ts'
import { describeScope } from '../edits/describeEdit.ts'
import type { useEditProposal } from '../edits/useEditProposal.ts'
import EditProposalView from './EditProposalView.vue'

/** An open proposal, from the first word of the model to the decision. */
const props = defineProps<{
  edit: ReturnType<typeof useEditProposal>
  current: Draft
  requested: boolean
  /** The proposal is being saved. */
  accepting: boolean
  outdated: boolean
}>()
defineEmits<{ accept: [proposalId: string]; cancel: []; reload: [] }>()

const { phase, request, plan, written, proposals, error } = props.edit

const testing = computed(() => props.current.angle_b !== '')
const scope = computed(() => describeScope(request.value?.scope ?? null, testing.value))
const status = computed(() => {
  if (plan.value === undefined) return 'Neyin değişeceği bulunuyor…'
  return plan.value.texts.length > 0 ? 'Metinler yazılıyor…' : 'Kitle hesaplanıyor…'
})
</script>

<template>
  <div class="panel">
    <header>
      <h2>{{ phase === 'preparing' ? 'Öneri hazırlanıyor' : 'Öneri' }}</h2>
      <p v-if="scope" class="scope">Yalnızca: <strong>{{ scope }}</strong></p>
      <p class="asked"><q>{{ request?.instruction }}</q></p>
      <p class="hint">Kampanya henüz değişmedi. Öneri açıkken sayfadaki kitle ve metinler düzenlenemez.</p>
    </header>

    <template v-if="phase === 'preparing'">
      <p role="status">{{ status }}</p>
      <dl v-if="written.length > 0">
        <div v-for="({ alternative, language, variant, field, text }, index) in written" :key="index">
          <dt>{{ nameText(language, variant, testing) }}, {{ fieldLabels[field] }}{{ plan && plan.alternatives > 1 ? ` (${alternative}. alternatif)` : '' }}</dt>
          <dd>{{ text }}</dd>
        </div>
      </dl>
      <div><button class="secondary" type="button" @click="$emit('cancel')">Vazgeç</button></div>
    </template>
    <EditProposalView
      v-else
      :proposals="proposals"
      :current="current"
      :requested="requested"
      :busy="accepting"
      :error="error"
      :outdated="outdated"
      @accept="$emit('accept', $event)"
      @cancel="$emit('cancel')"
      @reload="$emit('reload')"
    />
  </div>
</template>

<style scoped src="./EditPanel.css"></style>
