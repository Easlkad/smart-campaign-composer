<script setup lang="ts">
import { computed } from 'vue'

import { formatNumber } from '../format.ts'

const maxLength = 2000

const props = defineProps<{ busy: boolean; locked: boolean }>()
const emit = defineEmits<{ submit: [brief: string] }>()

const brief = defineModel<string>({ required: true })
const canSubmit = computed(() => !props.busy && brief.value.trim() !== '')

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
      v-model="brief"
      rows="5"
      :maxlength="maxLength"
      :disabled="busy || locked"
      placeholder="Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun."
    ></textarea>
    <div v-if="!locked" class="footer">
      <span class="count">{{ formatNumber(brief.length) }} / {{ formatNumber(maxLength) }}</span>
      <button type="submit" :disabled="!canSubmit">
        {{ busy ? 'Hedef kitle hazırlanıyor…' : 'Hedef kitleyi bul' }}
      </button>
    </div>
  </form>
</template>

<style scoped src="./BriefForm.css"></style>
