<script setup lang="ts">
import { describeTexts } from '../content/describeTexts.ts'
import type { TextState } from '../content/textDraft.ts'
import { nameLanguage } from '../segment/languages.ts'

defineProps<{ states: TextState[]; current: TextState }>()
defineEmits<{ select: [language: string] }>()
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
      {{ nameLanguage(state.language) }}<span v-if="describeTexts([state])"> · {{ describeTexts([state]) }}</span>
    </button>
  </div>
</template>

<style scoped src="./LanguageTabs.css"></style>
