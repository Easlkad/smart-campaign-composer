<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'

import type { Draft } from '../campaign/campaign.ts'
import { fieldLabels } from '../content/content.ts'
import { nameText } from '../content/nameText.ts'
import { describeScope } from '../edits/describeEdit.ts'
import type { EditRequest } from '../edits/edits.ts'
import type { useEditProposal } from '../edits/useEditProposal.ts'
import EditProposalView from './EditProposalView.vue'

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
const { phase, request, plan, written, proposals, error, open, close } = props.edit

const instruction = ref('')
const box = useTemplateRef('box')
const field = useTemplateRef('field')

const scope = computed(() => describeScope(request.value?.scope ?? null))
const testing = computed(() => props.current.angle_b !== '')
const status = computed(() => {
  if (plan.value === undefined) return 'Neyin değişeceği bulunuyor…'
  return plan.value.texts.length > 0 ? 'Metinler yazılıyor…' : 'Kitle hesaplanıyor…'
})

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

// The form and the proposal take turns, and the focus must not get lost in between.
watch(phase, async (now, before) => {
  await nextTick()
  if (document.activeElement !== document.body && document.activeElement !== box.value) return
  const failed = now === 'idle' && before === 'preparing'
  ;(failed ? field.value : box.value)?.focus({ preventScroll: true })
})
</script>

<template>
  <section ref="box" class="edit" aria-labelledby="edit-title" tabindex="-1">
    <form v-if="!open" @submit.prevent="submit">
      <label id="edit-title" for="instruction">Ne değişsin?</label>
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
      <div v-if="error" class="notice notice-danger failed" role="alert">
        <p>{{ error }}</p>
        <button v-if="outdated" type="button" @click="$emit('reload')">Güncel halini aç</button>
      </div>
      <p v-else-if="accepted !== undefined" class="notice notice-info" role="status">
        Öneri kabul edildi ve sürüm {{ accepted }} olarak kaydedildi. Geri almak için “Geçmiş”ten önceki sürüme dönebilirsiniz.
      </p>
    </form>

    <template v-else>
      <header>
        <h2 id="edit-title">{{ phase === 'preparing' ? 'Öneri hazırlanıyor' : 'Öneri' }}</h2>
        <p class="asked"><q>{{ request?.instruction }}</q><span v-if="scope" class="hint"> Yalnızca: {{ scope }}</span></p>
        <p class="hint">Kampanya henüz değişmedi. Öneri açıkken sayfadaki kitle ve metinler düzenlenemez.</p>
      </header>

      <template v-if="phase === 'preparing'">
        <p role="status">{{ status }}</p>
        <dl v-if="written.length > 0">
          <div v-for="({ alternative, language, variant, field: name, text }, index) in written" :key="index">
            <dt>{{ nameText(language, variant, testing) }}, {{ fieldLabels[name] }}{{ plan && plan.alternatives > 1 ? ` (${alternative}. seçenek)` : '' }}</dt>
            <dd>{{ text }}</dd>
          </div>
        </dl>
        <div><button class="secondary" type="button" @click="cancel">Vazgeç</button></div>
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
        @cancel="cancel"
        @reload="$emit('reload')"
      />
    </template>
  </section>
</template>

<style scoped src="./CampaignEdit.css"></style>
