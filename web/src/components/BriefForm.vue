<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'

import type { ExampleBrief } from '../api/info.ts'
import { formatNumber } from '../format.ts'

const maxLength = 2000

const props = defineProps<{ busy: boolean; locked: boolean; examples: ExampleBrief[] }>()
const emit = defineEmits<{ submit: [brief: string] }>()

const brief = defineModel<string>({ required: true })
const canSubmit = computed(() => !props.busy && brief.value.trim() !== '')

const input = useTemplateRef('input')
/** Examples never replace something that the marketer has written. */
const showExamples = computed(() => props.examples.length > 0 && !props.busy && !props.locked && brief.value.trim() === '')

/** Only fills in the text: sending it costs a call to the model. */
function tryExample(text: string) {
  brief.value = text
  input.value?.focus()
}

function submit() {
  if (canSubmit.value) {
    emit('submit', brief.value)
  }
}
</script>

<template>
  <form class="card form" @submit.prevent="submit">
    <label class="label" for="brief">Brief</label>
    <textarea
      id="brief"
      ref="input"
      v-model="brief"
      rows="5"
      :maxlength="maxLength"
      :disabled="busy || locked"
      placeholder="Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun."
    ></textarea>
    <div v-if="showExamples" class="examples" role="group" aria-labelledby="examples-label">
      <span id="examples-label" class="count">Örnekler:</span>
      <button v-for="example in examples" :key="example.title" class="secondary example" type="button" @click="tryExample(example.text)">
        {{ example.title }}
      </button>
    </div>
    <div v-if="!locked" class="footer">
      <span class="count">{{ formatNumber(brief.length) }} / {{ formatNumber(maxLength) }}</span>
      <button type="submit" :disabled="!canSubmit">
        {{ busy ? 'Hedef kitle hazırlanıyor…' : 'Hedef kitleyi bul' }}
      </button>
    </div>
  </form>
</template>

<style scoped src="./BriefForm.css"></style>
