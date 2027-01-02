<script setup lang="ts">
import { ref, useTemplateRef } from 'vue'

import type { StoredInstruction } from '../campaign/campaign.ts'
import { describeScope } from '../edits/describeEdit.ts'

defineProps<{
  instructions: StoredInstruction[]
  /** Whether there is an A/B test. */
  testing: boolean
  disabled: boolean
  locked: boolean
  /** The campaign waits for an approval, which another draft would take back. */
  requested: boolean
}>()
const emit = defineEmits<{ remove: [instruction: StoredInstruction] }>()

const title = useTemplateRef('title')
/** The section stays after the last one is gone, or the focus would be lost with it. */
const used = ref(false)

function remove(instruction: StoredInstruction) {
  used.value = true
  title.value?.focus({ preventScroll: true })
  emit('remove', instruction)
}
</script>

<template>
  <section v-if="instructions.length > 0 || used" class="instructions" aria-labelledby="instructions-title">
    <h2 id="instructions-title" ref="title" tabindex="-1">Talimatlar</h2>
    <p v-if="instructions.length === 0" class="note" role="status">Saklanan talimat kalmadı. Yeni metinler yalnızca brief’e göre yazılır.</p>
    <template v-else>
      <p v-if="!locked" class="note">
        Kabul ettiğiniz önerilerden. Metin yeniden yazdırılırsa bunlara da uyulur. Silmek şu anki metinleri değiştirmez.
        <template v-if="requested">Ama onay talebini düşürür.</template>
      </p>
      <ul>
        <li v-for="(instruction, index) in instructions" :key="index">
          <p class="text">{{ instruction.text }}</p>
          <p class="scope">{{ describeScope(instruction.scope, testing) || 'Bütün metinler' }}</p>
          <button v-if="!locked" class="secondary" type="button" :disabled="disabled" :aria-label="`Talimatı sil: ${instruction.text}`" @click="remove(instruction)">Sil</button>
        </li>
      </ul>
    </template>
  </section>
</template>

<style scoped src="./StoredInstructions.css"></style>
