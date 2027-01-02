<script setup lang="ts">
import { computed, ref } from 'vue'

import type { Draft } from '../campaign/campaign.ts'
import { describeSmsSizes, listRemarks } from '../edits/describeEdit.ts'
import type { EditProposal } from '../edits/edits.ts'
import { compareRevisions } from '../history/compareRevisions.ts'

const props = defineProps<{ proposals: EditProposal[]; current: Draft; busy: boolean }>()
const emit = defineEmits<{ accept: [proposalId: string] }>()

const chosen = ref<string>()

const alternatives = computed(() =>
  props.proposals.map((proposal) => ({
    id: proposal.proposal_id,
    fields: compareRevisions(props.current, proposal.draft).differences.map(({ name, after }) => ({ name, text: after.map(({ text }) => text).join('') })),
    sizes: describeSmsSizes(proposal),
    remarks: listRemarks(proposal),
  })),
)

function accept(id: string) {
  if (!props.busy) {
    chosen.value = id
    emit('accept', id)
  }
}
</script>

<template>
  <ol>
    <li v-for="({ id, fields, sizes, remarks }, index) in alternatives" :key="index">
      <h3>{{ index + 1 }}. alternatif</h3>
      <div v-for="{ name, text } in fields" :key="name">
        <p v-if="fields.length > 1" class="name">{{ name }}</p>
        <p class="text">{{ text }}</p>
      </div>
      <p v-for="{ text } in sizes" :key="text" class="size">{{ text }}</p>
      <p v-for="{ text, serious } in remarks" :key="text" class="notice" :class="serious ? 'notice-danger' : 'notice-warning'">{{ text }}</p>
      <p v-if="id === null" class="name">Şu anki metinle aynı.</p>
      <button v-else class="secondary" type="button" :aria-disabled="busy" :aria-label="`${index + 1}. alternatifi kabul et`" @click="accept(id)">
        {{ busy && chosen === id ? 'Kaydediliyor…' : 'Bunu kabul et' }}
      </button>
    </li>
  </ol>
</template>

<style scoped src="./AlternativeList.css"></style>
