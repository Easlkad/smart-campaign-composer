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
  <section v-if="preview" class="card preview" aria-labelledby="preview-title" :aria-busy="outdated">
    <header>
      <h2 id="preview-title">Önizleme</h2>
      <p class="hint">Hedef kitleden örnek müşteriler. İlki, adı ve şehri en uzun olandır.</p>
    </header>

    <div class="customers" role="group" aria-label="Örnek müşteri">
      <button
        v-for="(customer, index) in previews"
        :key="index"
        class="secondary customer"
        type="button"
        :aria-pressed="customer === preview"
        @click="selected = index"
      >
        {{ customer.first_name }} {{ customer.last_name }}, {{ customer.city }}
      </button>
    </div>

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
  </section>
</template>

<style scoped src="./MessagePreview.css"></style>
