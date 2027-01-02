<script setup lang="ts">
import { computed } from 'vue'

import type { FieldName, FieldSize, Problem } from '../content/content.ts'
import { describeProblem, describeWarning } from '../content/describeProblem.ts'
import { formatNumber } from '../format.ts'
import { noticeId } from '../notices/noticeId.ts'
import ClosableNotice from './ClosableNotice.vue'

const props = defineProps<{
  name: FieldName
  label: string
  /** What tells this text apart from others: its brief, language and variant. */
  subject: string[]
  text: string
  size?: FieldSize
  problems: Problem[]
  warnings: Problem[]
  readonly: boolean
  /** Without rows the field is a single line. */
  rows?: number
}>()
const emit = defineEmits<{ edit: [text: string] }>()

const tooLong = computed(() => props.size !== undefined && props.size.length > props.size.limit)

function onInput(event: Event) {
  emit('edit', (event.target as HTMLInputElement | HTMLTextAreaElement).value)
}
</script>

<template>
  <div class="field">
    <div class="heading">
      <label :for="name">{{ label }}</label>
      <span v-if="size" class="size" :class="{ 'size-exceeded': tooLong }">
        en fazla {{ formatNumber(size.length) }} / {{ formatNumber(size.limit) }}
      </span>
    </div>

    <component
      :is="rows ? 'textarea' : 'input'"
      :id="name"
      :value="text"
      :rows="rows"
      :readonly="readonly"
      :aria-invalid="tooLong || problems.length > 0"
      :aria-describedby="`${name}-notes`"
      @input="onInput"
    />

    <div :id="`${name}-notes`" class="notes" aria-live="polite">
      <p v-for="problem in problems" :key="problem.code + problem.value" class="problem">
        {{ describeProblem(problem) }}
      </p>
      <ClosableNotice
        v-for="warning in warnings"
        :id="noticeId(warning.code, ...subject, name, warning.value ?? '', text)"
        :key="warning.code + warning.value"
        tone="attention"
      >
        {{ describeWarning(warning) }}
      </ClosableNotice>
      <slot />
    </div>
  </div>
</template>

<style scoped src="./ContentField.css"></style>
