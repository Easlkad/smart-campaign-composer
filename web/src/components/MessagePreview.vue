<script setup lang="ts">
import { computed, ref } from 'vue'

import type { Preview } from '../content/content.ts'
import EmailPreview from './EmailPreview.vue'
import SmsPreview from './SmsPreview.vue'

const props = defineProps<{
  previews: Preview[]
  /** The texts have changed since these previews were made. */
  outdated: boolean
}>()

const selected = ref(0)
// Another segment can have fewer customers.
const preview = computed(() => props.previews[selected.value] ?? props.previews[0])
</script>

<template>
  <section v-if="preview" class="preview" aria-labelledby="preview-title" :aria-busy="outdated">
    <header>
      <h2 id="preview-title">Önizleme</h2>
      <select v-model="selected" class="customer" aria-label="Örnek müşteri">
        <option v-for="(customer, index) in previews" :key="index" :value="index">
          {{ customer.first_name }} {{ customer.last_name }}, {{ customer.city }}
        </option>
      </select>
    </header>

    <div class="messages" :class="{ outdated }">
      <SmsPreview :text="preview.content.sms" />
      <EmailPreview
        :subject="preview.content.email_subject"
        :body="preview.content.email_body"
        :recipient="`${preview.first_name} ${preview.last_name}`"
      />
    </div>
    <p class="hint">Örnekler hedef kitledendir. İlki, adı ve şehri en uzun olan müşteridir.</p>
  </section>
</template>

<style scoped src="./MessagePreview.css"></style>
