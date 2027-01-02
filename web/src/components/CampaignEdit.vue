<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'

import type { Draft } from '../campaign/campaign.ts'
import type { EditRequest } from '../edits/edits.ts'
import { useEditFocus } from '../edits/useEditFocus.ts'
import type { useEditProposal } from '../edits/useEditProposal.ts'
import EditPanel from './EditPanel.vue'
import EditResult from './EditResult.vue'

const props = defineProps<{
  edit: ReturnType<typeof useEditProposal>
  current: Draft
  /** Why nothing can be asked for now, empty otherwise. */
  obstacle: string
  requested: boolean
  /** The proposal is being saved. */
  accepting: boolean
  outdated: boolean
  /** The version that the last accepted proposal has become. */
  accepted?: number
}>()
const emit = defineEmits<{ ask: [request: EditRequest]; accept: [proposalId: string]; reload: [] }>()

const maxLength = 500
const { place, error, open, close } = props.edit

const instruction = ref('')
const box = useTemplateRef('box')
const field = useTemplateRef('field')

const here = computed(() => place.value === 'campaign')

function submit() {
  if (instruction.value.trim() !== '' && props.obstacle === '' && !open.value) {
    emit('ask', { instruction: instruction.value.trim(), scope: null })
  }
}

function submitWithEnter(event: KeyboardEvent) {
  // Enter also ends a letter that is still being composed.
  if (!event.isComposing) {
    event.preventDefault()
    submit()
  }
}

async function cancel() {
  close()
  await nextTick()
  field.value?.focus({ preventScroll: true })
}

watch(() => props.accepted, (version) => {
  if (version !== undefined) instruction.value = ''
})

useEditFocus(props.edit, (from) => from === 'campaign', box, field)
</script>

<template>
  <section ref="box" class="edit" aria-label="Kampanyayı talimatla değiştir" tabindex="-1">
    <form v-if="!open || !here" :inert="open" @submit.prevent="submit">
      <label for="instruction">Ne değişsin?</label>
      <div class="row">
        <textarea
          id="instruction"
          ref="field"
          v-model="instruction"
          rows="1"
          :maxlength="maxLength"
          placeholder="Örneğin: İzmir’i de ekle, SMS’i daha samimi yap"
          aria-describedby="edit-hint"
          @keydown.enter.exact="submitWithEnter"
        ></textarea>
        <button class="secondary" type="submit" :disabled="instruction.trim() === '' || obstacle !== ''">Öneri iste</button>
      </div>
      <p id="edit-hint" class="hint">{{ obstacle || 'Önce farkı görürsünüz. Siz kabul edene kadar kampanya değişmez.' }}</p>
      <EditResult v-if="here" :error="error" :outdated="outdated" :accepted="accepted" @reload="$emit('reload')" />
    </form>

    <EditPanel
      v-else
      :edit="edit"
      :current="current"
      :requested="requested"
      :accepting="accepting"
      :outdated="outdated"
      @accept="$emit('accept', $event)"
      @cancel="cancel"
      @reload="$emit('reload')"
    />
  </section>
</template>

<style scoped src="./CampaignEdit.css"></style>
