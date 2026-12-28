<script setup lang="ts">
import { computed } from 'vue'

import type { Content, ContentDraft, FieldName, FieldSize } from '../content/content.ts'
import ContentField from './ContentField.vue'

const fields: { name: FieldName; label: string; rows?: number }[] = [
  { name: 'sms', label: 'SMS', rows: 4 },
  { name: 'email_subject', label: 'Email konusu' },
  { name: 'email_body', label: 'Email metni', rows: 9 },
]

const props = defineProps<{
  texts: Content
  sizes: Partial<Record<FieldName, FieldSize>>
  review?: ContentDraft
  writing: boolean
  locked: boolean
}>()
const emit = defineEmits<{ edit: [field: FieldName, text: string] }>()

const waiting = computed(() => props.writing && Object.keys(props.sizes).length === 0)
const status = computed(() => {
  if (waiting.value) return 'Mesajlar hazırlanıyor…'
  if (props.writing) return 'Yazılıyor…'
  if (props.locked) return 'Kampanya onaylandığı için metinler değiştirilemez.'
  return 'Metinleri düzenleyebilirsiniz.'
})
const smsParts = computed(() => props.review?.sms_size.parts ?? 1)

function findingsOf(kind: 'problems' | 'warnings', name: FieldName) {
  return props.review?.[kind].filter((finding) => finding.path === name) ?? []
}
</script>

<template>
  <section class="card editor" aria-labelledby="content-title" :aria-busy="writing">
    <header>
      <h2 id="content-title">Mesajlar</h2>
      <p class="status" role="status">{{ status }}</p>
    </header>

    <ContentField
      v-for="field in fields"
      :key="field.name"
      :name="field.name"
      :label="field.label"
      :rows="field.rows"
      :text="texts[field.name]"
      :size="sizes[field.name]"
      :problems="findingsOf('problems', field.name)"
      :warnings="findingsOf('warnings', field.name)"
      :readonly="writing || locked"
      @edit="(text) => emit('edit', field.name, text)"
    >
      <p v-if="field.name === 'sms' && smsParts > 1">
        Kişi başına {{ smsParts }} SMS olarak ücretlendirilir.
        <template v-if="review?.sms_size.encoding === 'UCS-2'">
          ş, ğ, ı gibi harfler veya emoji varsa bir SMS’e yalnızca 70 karakter sığar.
        </template>
      </p>
    </ContentField>

    <p class="hint">
      <code v-pre>{{first_name}}</code>, <code v-pre>{{last_name}}</code> ve <code v-pre>{{city}}</code>
      gönderirken her müşterinin adı, soyadı ve şehriyle değişir. Karakter sayısı en uzun değerlerle hesaplanır.
    </p>
  </section>
</template>

<style scoped src="./ContentEditor.css"></style>
