<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'

import type { Draft } from '../campaign/campaign.ts'
import type { Variant } from '../content/variants.ts'
import { describeScope } from '../edits/describeEdit.ts'
import type { Channel, EditPlace, EditRequest } from '../edits/edits.ts'
import { quickEdits, scopeOf } from '../edits/quickEdits.ts'
import { useEditFocus } from '../edits/useEditFocus.ts'
import type { useEditProposal } from '../edits/useEditProposal.ts'
import EditPanel from './EditPanel.vue'
import EditResult from './EditResult.vue'

/** Buttons for one place in the editor, and the proposal that they lead to. */
const props = defineProps<{
  place: EditPlace
  language: string
  variant: Variant
  /** Whether there is an A/B test. The saved campaign learns of a new one only with the next save. */
  testing: boolean
  /** Without a channel the place brings its own buttons. */
  channel?: Channel
  edit: ReturnType<typeof useEditProposal>
  current: Draft
  /** Why nothing can be asked for now, empty otherwise. */
  obstacle: string
  requested: boolean
  accepting: boolean
  outdated: boolean
  accepted?: number
}>()
const emit = defineEmits<{ ask: [request: EditRequest]; accept: [proposalId: string]; reload: [] }>()

const { open, place: openPlace, error, close } = props.edit
const box = useTemplateRef('box')
const here = computed(() => openPlace.value === props.place)

const scope = computed(() => (props.channel ? scopeOf(props.language, props.variant, props.channel) : null))
const target = computed(() => describeScope(scope.value, props.testing))

useEditFocus(props.edit, (place) => place === props.place, box)
</script>

<template>
  <section ref="box" class="quick" :aria-label="target ? `${target} için öneri` : 'Çeviri önerisi'" tabindex="-1">
    <EditPanel
      v-if="open && here"
      class="open"
      :edit="edit"
      :current="current"
      :requested="requested"
      :accepting="accepting"
      :outdated="outdated"
      @accept="$emit('accept', $event)"
      @cancel="close"
      @reload="$emit('reload')"
    />
    <div v-else class="idle" :inert="open">
      <slot>
        <div class="row">
          <span class="target"><strong>{{ target }}</strong> için öner:</span>
          <button v-for="{ name, instruction } in quickEdits" :key="name" type="button" :disabled="obstacle !== ''" @click="emit('ask', { instruction, scope })">{{ name }}</button>
        </div>
      </slot>
      <p v-if="obstacle" class="target">{{ obstacle }}</p>
      <EditResult v-if="here" :error="error" :outdated="outdated" :accepted="accepted" @reload="$emit('reload')" />
    </div>
  </section>
</template>

<style scoped src="./QuickEdit.css"></style>
