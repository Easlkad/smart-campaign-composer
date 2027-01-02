<script setup lang="ts">
import { computed, ref } from 'vue'

import type { Draft } from '../campaign/campaign.ts'
import { describeReason, listNewInstructions, listRemarks, nameOutdated } from '../edits/describeEdit.ts'
import type { EditProposal } from '../edits/edits.ts'
import { compareRevisions } from '../history/compareRevisions.ts'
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

const chosen = ref(0)
const proposal = computed(() => props.proposals[chosen.value] ?? props.proposals[0]!)
const comparison = computed(() => compareRevisions(props.current, proposal.value.draft))
const remarks = computed(() => listRemarks(proposal.value))

const lasting = computed(() => listNewInstructions(proposal.value, props.current.instructions))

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

    <div v-if="proposals.length > 1" class="buttons" role="group" aria-label="Seçenekler">
      <button v-for="(_, index) in proposals" :key="index" class="secondary" type="button" :aria-pressed="index === chosen" :disabled="busy" @click="chosen = index">
        {{ index + 1 }}. seçenek
      </button>
    </div>

    <p v-if="proposal.proposal_id === null" class="nothing">Bu talimatla kampanyada değişecek bir şey yok.</p>
    <template v-else>
      <section v-if="otherPeople">
        <h3>Kitle</h3>
        <AudienceChangeTable :change="proposal.audience" />
      </section>

      <section class="changes">
        <h3>Değişecekler</h3>
        <p class="heads before-after" aria-hidden="true"><strong>Şimdi</strong><strong>Öneri</strong></p>
        <DifferenceList :differences="comparison.differences" />
        <p class="muted">Aynı kalacak: {{ [...(otherPeople ? [] : ['Kitledeki kişiler']), ...comparison.unchanged].join(' · ') }}</p>
      </section>

      <p v-if="lasting.length > 0" class="lasting">
        Bu metinler sonra yeniden yazdırılırsa da geçerli olacak: <template v-for="(text, index) in lasting" :key="text">{{ index > 0 ? ', ' : '' }}<q>{{ text }}</q></template>
      </p>
      <ul v-if="remarks.length > 0" class="remarks">
        <li v-for="{ text, serious } in remarks" :key="text" class="notice" :class="serious ? 'notice-danger' : 'notice-warning'">{{ text }}</li>
      </ul>
      <p v-if="proposal.outdated.length > 0" class="notice notice-warning">
        Yeni kitle için gözden geçirmeniz gerekecek metin: {{ nameOutdated(proposal) }}. Önceki kitleye göre yazıldı.
      </p>
      <p v-if="requested" class="notice notice-warning"><strong>Kabul ederseniz onay talebi düşer.</strong> Kampanyayı yeniden onaya göndermek gerekir.</p>
    </template>

    <p v-if="error" class="notice notice-danger" role="alert">{{ error }}</p>
    <div class="buttons">
      <button v-if="outdated" type="button" @click="$emit('reload')">Güncel halini aç</button>
      <button v-else-if="proposal.proposal_id !== null" type="button" :aria-disabled="busy" @click="accept">{{ busy ? 'Kaydediliyor…' : 'Tamamını kabul et' }}</button>
      <button class="secondary" type="button" :disabled="busy" @click="$emit('cancel')">{{ proposal.proposal_id === null ? 'Kapat' : 'Vazgeç' }}</button>
    </div>
  </div>
</template>

<style scoped src="./EditProposalView.css"></style>
