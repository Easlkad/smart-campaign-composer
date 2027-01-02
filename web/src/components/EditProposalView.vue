<script setup lang="ts">
import { computed } from 'vue'

import type { Draft } from '../campaign/campaign.ts'
import { describeReason, describeSmsSizes, listRemarks, nameOutdated } from '../edits/describeEdit.ts'
import type { EditProposal } from '../edits/edits.ts'
import { compareRevisions } from '../history/compareRevisions.ts'
import AlternativeList from './AlternativeList.vue'
import AudienceChangeTable from './AudienceChangeTable.vue'
import DifferenceList from './DifferenceList.vue'

const props = defineProps<{
  /** More than one are alternatives to each other. */
  proposals: EditProposal[]
  /** The campaign as it is now. */
  current: Draft
  /** The campaign waits for an approval, which a new version ends. */
  requested: boolean
  busy: boolean
  error: string
  /** The campaign was changed somewhere else, so this proposal is worth nothing anymore. */
  outdated: boolean
}>()
const emit = defineEmits<{ accept: [proposalId: string]; cancel: []; reload: [] }>()

/** Alternatives differ only in their texts. */
const proposal = computed(() => props.proposals[0]!)
const acceptable = computed(() => props.proposals.some(({ proposal_id }) => proposal_id !== null))
const sizes = computed(() => describeSmsSizes(proposal.value))
const comparison = computed(() => compareRevisions(props.current, proposal.value.draft))
const remarks = computed(() => listRemarks(proposal.value))

const otherPeople = computed(() => proposal.value.changes.rule || proposal.value.audience.joined.total + proposal.value.audience.left.total > 0)

function accept() {
  if (!props.busy && proposal.value.proposal_id !== null) emit('accept', proposal.value.proposal_id)
}
</script>

<template>
  <div class="proposal">
    <div v-if="proposal.unfulfilled.length > 0" class="notice notice-warning unfulfilled">
      <h3>Yapılamayanlar</h3>
      <ul>
        <li v-for="{ quote, reason } in proposal.unfulfilled" :key="quote"><q>{{ quote }}</q> {{ describeReason(reason) }}</li>
      </ul>
    </div>

    <AlternativeList v-if="proposals.length > 1" :proposals="proposals" :current="current" :busy="busy" @accept="$emit('accept', $event)" />
    <p v-else-if="proposal.proposal_id === null" class="nothing">Bu talimatla kampanyada değişecek bir şey yok.</p>
    <template v-else>
      <section v-if="otherPeople">
        <h3>Kitle</h3>
        <AudienceChangeTable :change="proposal.audience" />
      </section>

      <section class="changes">
        <h3>Değişecekler</h3>
        <p class="heads before-after" aria-hidden="true"><strong>Şimdi</strong><strong>Öneri</strong></p>
        <DifferenceList :differences="comparison.differences" />
        <p v-if="proposal.scope" class="muted">Hedef kitle ve diğer metinler aynı kalacak.</p>
        <p v-else class="muted">Aynı kalacak: {{ [...(otherPeople ? [] : ['Kitledeki kişiler']), ...comparison.unchanged].join(' · ') }}</p>
        <p v-for="{ text } in sizes" :key="text" class="size">{{ text }}</p>
      </section>

      <ul v-if="remarks.length > 0" class="remarks">
        <li v-for="{ text, serious } in remarks" :key="text" class="notice" :class="serious ? 'notice-danger' : 'notice-warning'">{{ text }}</li>
      </ul>
      <p v-if="proposal.outdated.length > 0" class="notice notice-warning">
        Yeni kitle için gözden geçirmeniz gerekecek metin: {{ nameOutdated(proposal) }}. Önceki kitleye göre yazıldı.
      </p>
    </template>
    <p v-if="requested && acceptable" class="notice notice-warning"><strong>Kabul ederseniz onay talebi düşer.</strong> Kampanyayı yeniden onaya göndermek gerekir.</p>

    <p v-if="error" class="notice notice-danger" role="alert">{{ error }}</p>
    <div class="buttons">
      <button v-if="outdated" type="button" @click="$emit('reload')">Güncel halini aç</button>
      <button v-else-if="proposals.length === 1 && acceptable" type="button" :aria-disabled="busy" @click="accept">{{ busy ? 'Kaydediliyor…' : 'Tamamını kabul et' }}</button>
      <button class="secondary" type="button" :disabled="busy" @click="$emit('cancel')">{{ !acceptable ? 'Kapat' : 'Vazgeç' }}</button>
    </div>
  </div>
</template>

<style scoped src="./EditProposalView.css"></style>
