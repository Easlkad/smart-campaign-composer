<script setup lang="ts">
import { computed } from 'vue'

import { fieldLabels, type FieldName } from '../content/content.ts'
import type { TextState } from '../content/textDraft.ts'
import type { Angle, Variant } from '../content/variants.ts'
import type { Channel } from '../edits/edits.ts'
import { nameLanguage } from '../segment/languages.ts'
import ContentField from './ContentField.vue'
import LanguageTabs from './LanguageTabs.vue'
import VariantPicker from './VariantPicker.vue'
import VariantTabs from './VariantTabs.vue'

/** A channel follows its last field. */
const fields: { name: FieldName; rows?: number; ends?: Channel }[] = [{ name: 'sms', rows: 4, ends: 'sms' }, { name: 'email_subject' }, { name: 'email_body', rows: 9, ends: 'email' }]

const props = defineProps<{
  /** One for each language, and in an A/B test one more for text B. */
  states: TextState[]
  /** The text on the screen. */
  current: TextState
  /** What the texts were asked for, which decides what is worth a warning. */
  brief: string
  /** Any of the texts is being written. */
  writing: boolean
  /** A new text needs a saved campaign, where a refusal can be recorded. */
  mayWrite: boolean
  locked: boolean
  /** What an edit does or has done to the request for approval, empty without one. */
  requestWarning: string
  /** The angle of text B, empty without an A/B test. */
  angle: Angle | ''
  /** Undefined until they are loaded. */
  trustedSites?: string[]
  /** The one language that cannot be taken away. */
  mainLanguage: string
  /** The languages that somebody in the audience gets a text in. */
  neededLanguages: string[]
  /** A proposal is open in here, and everything around it has to wait. */
  paused: boolean
}>()
defineSlots<{
  /** Suggestions for the texts of one channel. */
  suggest?(props: { channel: Channel }): unknown
  /** What can be done about a missing text besides writing it. */
  missing?(): unknown
}>()
const emit = defineEmits<{
  edit: [field: FieldName, text: string]
  select: [chosen: { language?: string; variant?: Variant }]
  write: [language: string, variant: Variant]
  addVariant: [angle: Angle]
  removeVariant: []
}>()

/** The texts of the same variant in every language. */
const translations = computed(() => props.states.filter((state) => state.variant === props.current.variant))
/** Text B can only be written next to a finished text A. */
const needsOriginal = computed(
  () =>
    props.current.variant === 'b' &&
    !props.states.some(({ language, variant, phase }) => language === props.current.language && variant === 'a' && phase === 'editing'),
)
/** Nobody gets this text, so the model is not asked for it. */
const unread = computed(() => !props.neededLanguages.includes(props.current.language))
const finishedLanguages = computed(() =>
  props.states.filter((state) => state.phase === 'editing' && props.neededLanguages.includes(state.language)).length,
)
const title = computed(() => `${nameLanguage(props.current.language)} ${props.current.variant === 'b' ? 'B metni' : 'metin'}`)

const waiting = computed(() => props.writing && props.states.every((state) => Object.keys(state.sizes).length === 0))
const status = computed(() => {
  if (waiting.value) return 'Mesajlar hazırlanıyor…'
  if (props.writing) return 'Yazılıyor…'
  if (props.locked) return 'Bu kampanyanın metinleri artık değiştirilemez.'
  // What to do instead is said where the text would be.
  if (props.current.phase === 'empty') return ''
  return 'Metinleri düzenleyebilirsiniz.'
})
const smsParts = computed(() => props.current.review?.sms_size.parts ?? 1)

function findingsOf(kind: 'problems' | 'warnings', name: FieldName) {
  return props.current.review?.[kind].filter((finding) => finding.path === name) ?? []
}
</script>

<template>
  <section class="editor" :class="{ warned: requestWarning }" aria-label="Mesajlar" :aria-busy="writing">
    <div class="group" :inert="paused">
      <header>
        <h2>Mesajlar</h2>
        <p class="status" role="status">{{ status }}</p>
      </header>

      <!-- It stays in sight, because the first key already changes the campaign. -->
      <p v-if="requestWarning" class="notice notice-warning request">{{ requestWarning }}</p>

      <VariantTabs
        v-if="angle !== ''"
        :states="states"
        :current="current"
        :angle="angle"
        :locked="locked || writing"
        @select="(variant) => emit('select', { variant })"
        @remove="emit('removeVariant')"
      />
      <LanguageTabs
        v-if="translations.length > 1"
        :states="translations"
        :current="current"
        @select="(language) => emit('select', { language })"
      />

      <p v-if="current.error" class="notice notice-danger" role="alert">{{ current.error }}</p>
    </div>
    <div v-if="current.phase === 'empty'" class="missing">
      <p :inert="paused">{{ title }} henüz yok.</p>
      <p v-if="unread && !locked">
        Bu kitlede bu metni alacak, izni olan kimse yok, bu yüzden yazdırılmaz.
        {{ current.language === mainLanguage ? 'Onaya göndermek için B’yi kaldırın.' : 'Onaya göndermek için bu dili “Mesaj dilleri”nden çıkarın.' }}
      </p>
      <p v-else-if="needsOriginal">Önce aynı dildeki A metnini yazdırın. B metni ondan sonra kendiliğinden yazılır.</p>
      <button v-else-if="!locked" type="button" :inert="paused" :disabled="writing || !mayWrite" @click="emit('write', current.language, current.variant)">
        {{ nameLanguage(current.language) }} {{ current.variant === 'b' ? 'B metnini' : 'metni' }} yaz
      </button>
      <slot v-if="!unread" name="missing" />
    </div>
    <template v-else>
      <template v-for="field in fields" :key="field.name">
        <ContentField
          :inert="paused"
          :name="field.name"
          :subject="[brief, current.language, current.variant]"
          :label="fieldLabels[field.name]"
          :rows="field.rows"
          :text="current.content[field.name]"
          :size="current.sizes[field.name]"
          :problems="findingsOf('problems', field.name)"
          :warnings="findingsOf('warnings', field.name)"
          :readonly="writing || locked"
          @edit="(text) => emit('edit', field.name, text)"
        >
          <p v-if="field.name === 'sms' && smsParts > 1">
            Önizlemedeki örnek müşterilere göre kişi başına {{ smsParts }} SMS olarak ücretlendirilir, bazı kişilerde farklı olabilir.
            <template v-if="current.review?.sms_size.encoding === 'UCS-2'">
              ş, ğ, ı gibi harfler veya emoji varsa bir SMS’e yalnızca 70 karakter sığar.
            </template>
          </p>
        </ContentField>
        <slot v-if="field.ends && !unread" name="suggest" :channel="field.ends" />
      </template>

      <div class="group" :inert="paused">
        <p v-if="unread && !locked" class="hint">Bu kitlede bu metni alacak, izni olan kimse yok. Metin saklanır, ama yapay zekâya yeniden yazdırılmaz.</p>
        <button v-else-if="!locked" class="secondary rewrite" type="button" :disabled="writing || !mayWrite" @click="emit('write', current.language, current.variant)">
          Bu metni yeniden yaz
        </button>
        <p class="hint">
          <code v-pre>{{first_name}}</code>, <code v-pre>{{last_name}}</code> ve <code v-pre>{{city}}</code>
          gönderirken her müşterinin adı, soyadı ve şehriyle değişir. Sayaç en uzun ad, soyad ve şehirle hesaplanır, çoğu müşteride metin daha kısadır.
        </p>
        <p v-if="trustedSites && !locked" class="hint">
          {{ trustedSites.length > 0 ? `Yalnızca şu adreslere, https:// ile link verilebilir: ${trustedSites.join(', ')}` : 'Mesajlarda link kullanılamaz.' }}
        </p>
      </div>
    </template>

    <VariantPicker
      v-if="angle === '' && !locked"
      :inert="paused"
      :disabled="writing || !mayWrite || finishedLanguages === 0"
      :languageCount="finishedLanguages"
      @add="(chosen) => emit('addVariant', chosen)"
    />
  </section>
</template>

<style scoped src="./ContentEditor.css"></style>
