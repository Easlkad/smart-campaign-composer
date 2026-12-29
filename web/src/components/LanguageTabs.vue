<script setup lang="ts">
import type { TextState } from '../content/textDraft.ts'
import { nameLanguage } from '../segment/languages.ts'

defineProps<{ states: TextState[]; current: TextState }>()
defineEmits<{ select: [language: string] }>()

/** Problems of a text that is not on the screen must not go unnoticed. */
function describe({ phase, error, review }: TextState): string {
  if (phase === 'writing') return 'yazılıyor'
  if (phase === 'empty') return error === '' ? 'yok' : 'yazılamadı'
  return review && review.problems.length > 0 ? 'hatalı' : ''
}
</script>

<template>
  <div class="tabs" role="group" aria-label="Metnin dili">
    <button
      v-for="state in states"
      :key="state.language"
      class="secondary tab"
      type="button"
      :aria-pressed="state === current"
      @click="$emit('select', state.language)"
    >
      {{ nameLanguage(state.language) }}<span v-if="describe(state)"> · {{ describe(state) }}</span>
    </button>
  </div>
</template>

<style scoped src="./LanguageTabs.css"></style>
