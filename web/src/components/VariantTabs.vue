<script setup lang="ts">
import { describeTexts } from '../content/describeTexts.ts'
import type { TextState } from '../content/textDraft.ts'
import { nameAngle, type Angle, type Variant } from '../content/variants.ts'

const props = defineProps<{ states: TextState[]; current: TextState; angle: Angle; locked: boolean }>()
defineEmits<{ select: [variant: Variant]; remove: [] }>()

const variants: Variant[] = ['a', 'b']

function describe(variant: Variant): string {
  return describeTexts(props.states.filter((state) => state.variant === variant))
}
</script>

<template>
  <div class="variants">
    <div class="tabs" role="group" aria-label="A/B testinin metni">
      <button
        v-for="variant in variants"
        :key="variant"
        class="secondary tab"
        type="button"
        :aria-pressed="variant === current.variant"
        @click="$emit('select', variant)"
      >
        {{ variant === 'a' ? 'A · ilk metin' : `B · açı: ${nameAngle(angle)}` }}<span v-if="describe(variant)"> · {{ describe(variant) }}</span>
      </button>
    </div>
    <button v-if="!locked" class="secondary" type="button" @click="$emit('remove')">B’yi kaldır</button>
  </div>
</template>

<style scoped src="./LanguageTabs.css"></style>
<style scoped src="./VariantTabs.css"></style>
