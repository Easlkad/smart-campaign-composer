<script setup lang="ts">
import { formatNumber } from '../format.ts'
import { describeReading } from '../segment/describeReading.ts'
import type { Reading } from '../segment/rule.ts'

defineProps<{
  readings: Reading[]
  /** The reading that the rule follows now. */
  current?: Reading
  accepted: boolean
  /** The numbers could not be loaded. */
  failed: boolean
  /** The rule cannot be changed right now. */
  busy: boolean
  /** Why the other reading could not be applied. */
  error: string
}>()
defineEmits<{ choose: [reading: Reading]; retry: [] }>()
</script>

<template>
  <div v-if="failed" class="notice notice-danger question" role="alert">
    <p>“Veya”nın kaç kişiyi seçtiği hesaplanamadı. Bunu görmeden devam edilemez.</p>
    <button class="secondary" type="button" @click="$emit('retry')">Yeniden dene</button>
  </div>
  <p v-else-if="readings.length === 0" role="status">“Veya” için kişi sayıları hesaplanıyor…</p>
  <fieldset v-else class="notice question" :class="accepted ? 'notice-info' : 'notice-warning'">
    <legend>{{ readings.length > 1 ? 'Brief’teki “veya” hangisi?' : '“Veya” doğru anlaşılmış mı?' }}</legend>
    <!-- After an error the browser would still show the choice that failed. -->
    <label v-for="(reading, index) in readings" :key="index + error">
      <input
        type="radio"
        name="reading"
        :checked="accepted && reading === current"
        :disabled="busy"
        @change="$emit('choose', reading)"
      />
      <span>
        {{ describeReading(reading.rule) }}
        <strong>{{ formatNumber(reading.total) }} kişi</strong>
      </span>
    </label>
    <p class="hint">
      {{ accepted ? 'Seçiminiz bu kitle için geçerli.' : 'Mesaj yazdırmak ve onaylamak için seçin.' }}
      Hiçbiri doğru değilse kuralı “Düzenle” ile değiştirin.
    </p>
    <p v-if="error" role="alert">{{ error }}</p>
  </fieldset>
</template>

<style scoped src="./ReadingQuestion.css"></style>
