<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'

import type { ExampleBrief } from '../api/info.ts'
import { formatNumber } from '../format.ts'

const maxLength = 2000

const props = defineProps<{
  busy: boolean
  locked: boolean
  examples: ExampleBrief[]
  /** The brief that the audience below belongs to, once there is one. */
  used?: string
}>()
const emit = defineEmits<{ submit: [brief: string] }>()

const brief = defineModel<string>({ required: true })
const canSubmit = computed(() => !props.busy && brief.value.trim() !== '')

const input = useTemplateRef('input')

/** A brief that has done its work is only read, until the marketer wants to change it. */
const editing = ref(false)
const reading = computed(() => props.locked || (props.used !== undefined && !editing.value))
watch(() => props.used, () => (editing.value = false))

async function edit() {
  editing.value = true
  await nextTick()
  input.value?.focus()
}

function cancel() {
  brief.value = props.used ?? brief.value
  editing.value = false
}

/** Examples never replace something that the marketer has written. */
const showExamples = computed(() => props.examples.length > 0 && !props.busy && brief.value.trim() === '')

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
  <section v-if="reading" class="form" aria-labelledby="brief-title">
    <header>
      <h2 id="brief-title">Brief</h2>
      <button v-if="!locked" class="secondary" type="button" aria-label="Brief’i düzenle" @click="edit">Düzenle</button>
    </header>
    <p class="text">{{ brief }}</p>
  </section>
  <form v-else class="form" @submit.prevent="submit">
    <label class="label" for="brief">Brief</label>
    <textarea
      id="brief"
      ref="input"
      v-model="brief"
      rows="5"
      :maxlength="maxLength"
      :disabled="busy"
      placeholder="Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun."
    ></textarea>
    <div v-if="showExamples" class="examples" role="group" aria-labelledby="examples-label">
      <span id="examples-label" class="count">Örnekler:</span>
      <button v-for="example in examples" :key="example.title" class="secondary example" type="button" @click="tryExample(example.text)">
        {{ example.title }}
      </button>
    </div>
    <div class="footer">
      <span class="count">{{ formatNumber(brief.length) }} / {{ formatNumber(maxLength) }}</span>
      <button v-if="used !== undefined" class="secondary" type="button" @click="cancel">Vazgeç</button>
      <button type="submit" :disabled="!canSubmit">
        {{ busy ? 'Hedef kitle hazırlanıyor…' : 'Hedef kitleyi bul' }}
      </button>
    </div>
  </form>
</template>

<style scoped src="./BriefForm.css"></style>
