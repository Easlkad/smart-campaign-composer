<script setup lang="ts">
import { computed, ref } from 'vue'

import type { Preview } from '../content/content.ts'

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
      <article class="message" aria-label="SMS">
        <h3>SMS</h3>
        <p class="sms">{{ preview.content.sms }}</p>
      </article>
      <article class="message" aria-label="Email">
        <h3>Email</h3>
        <div class="email">
          <p class="subject">{{ preview.content.email_subject }}</p>
          <p class="body">{{ preview.content.email_body }}</p>
        </div>
      </article>
    </div>
    <p class="hint">Örnekler hedef kitledendir. İlki, adı ve şehri en uzun olan müşteridir.</p>
  </section>
</template>

<style scoped src="./MessagePreview.css"></style>
