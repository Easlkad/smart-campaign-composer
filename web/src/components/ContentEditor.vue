<script setup lang="ts">
import { computed } from 'vue'

import type { FieldName } from '../content/content.ts'
import type { TextState } from '../content/textDraft.ts'
import { nameLanguage } from '../segment/languages.ts'
import ContentField from './ContentField.vue'
import LanguageTabs from './LanguageTabs.vue'

const fields: { name: FieldName; label: string; rows?: number }[] = [
  { name: 'sms', label: 'SMS', rows: 4 },
  { name: 'email_subject', label: 'Email konusu' },
  { name: 'email_body', label: 'Email metni', rows: 9 },
]

const props = defineProps<{
  /** One for each language. */
  states: TextState[]
  /** The text on the screen. */
  current: TextState
  /** Any of the texts is being written. */
  writing: boolean
  locked: boolean
}>()
const emit = defineEmits<{ edit: [field: FieldName, text: string]; select: [language: string]; write: [language: string] }>()

const waiting = computed(() => props.writing && props.states.every((state) => Object.keys(state.sizes).length === 0))
const status = computed(() => {
  if (waiting.value) return 'Mesajlar hazırlanıyor…'
  if (props.writing) return 'Yazılıyor…'
  if (props.locked) return 'Kampanya onaylandığı için metinler değiştirilemez.'
  return 'Metinleri düzenleyebilirsiniz.'
})
const smsParts = computed(() => props.current.review?.sms_size.parts ?? 1)

function findingsOf(kind: 'problems' | 'warnings', name: FieldName) {
  return props.current.review?.[kind].filter((finding) => finding.path === name) ?? []
}
</script>

<template>
  <section class="card editor" aria-labelledby="content-title" :aria-busy="writing">
    <header>
      <h2 id="content-title">Mesajlar</h2>
      <p class="status" role="status">{{ status }}</p>
    </header>

    <LanguageTabs v-if="states.length > 1" :states="states" :current="current" @select="(language) => emit('select', language)" />

    <p v-if="current.error" class="notice notice-danger" role="alert">{{ current.error }}</p>
    <div v-if="current.phase === 'empty'" class="missing">
      <p>{{ nameLanguage(current.language) }} metin henüz yok.</p>
      <button v-if="!locked" type="button" :disabled="writing" @click="emit('write', current.language)">
        {{ nameLanguage(current.language) }} metni yaz
      </button>
    </div>
    <template v-else>
      <ContentField
        v-for="field in fields"
        :key="field.name"
        :name="field.name"
        :label="field.label"
        :rows="field.rows"
        :text="current.content[field.name]"
        :size="current.sizes[field.name]"
        :problems="findingsOf('problems', field.name)"
        :warnings="findingsOf('warnings', field.name)"
        :readonly="writing || locked"
        @edit="(text) => emit('edit', field.name, text)"
      >
        <p v-if="field.name === 'sms' && smsParts > 1">
          Kişi başına {{ smsParts }} SMS olarak ücretlendirilir.
          <template v-if="current.review?.sms_size.encoding === 'UCS-2'">
            ş, ğ, ı gibi harfler veya emoji varsa bir SMS’e yalnızca 70 karakter sığar.
          </template>
        </p>
      </ContentField>

      <p class="hint">
        <code v-pre>{{first_name}}</code>, <code v-pre>{{last_name}}</code> ve <code v-pre>{{city}}</code>
        gönderirken her müşterinin adı, soyadı ve şehriyle değişir. Karakter sayısı en uzun değerlerle hesaplanır.
      </p>
    </template>
  </section>
</template>

<style scoped src="./ContentEditor.css"></style>
