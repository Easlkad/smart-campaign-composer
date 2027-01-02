<script setup lang="ts">
import { computed, ref, watch } from 'vue'

import type { Readiness } from '../campaign/readiness.ts'
import type { Campaign, Decision } from '../campaign/campaign.ts'
import { findStartProblem, fromTurkeyClock } from '../campaign/schedule.ts'
import { formatDateTime, formatNumber } from '../format.ts'
import { assignTexts, nameLanguage, planLanguages } from '../segment/languages.ts'
import { selectsEveryone as hasNoConditions, type Audience, type Gap, type Rule } from '../segment/rule.ts'
import { useVariantCounts } from '../content/useVariantCounts.ts'
import { nameAngle, type Angle } from '../content/variants.ts'
import { noticeId } from '../notices/noticeId.ts'
import ClosableNotice from './ClosableNotice.vue'
import GapList from './GapList.vue'
import RecipientTable from './RecipientTable.vue'
import StartPicker from './StartPicker.vue'
import VariantTable from './VariantTable.vue'

const props = defineProps<{
  audience: Audience
  rule: Rule
  mainLanguage: string
  /** The languages that the campaign has a text in. */
  textLanguages: string[]
  /** The angle of text B, empty without an A/B test. */
  angle: Angle | ''
  /** Languages that have text A but no text B. */
  missingVariants: string[]
  /** The campaign as the server knows it. */
  saved?: Campaign
  /** The parts of the brief that the marketer has to accept as missing. */
  gaps: Gap[]
  /** The approved campaign, undefined before the approval. */
  approved?: Campaign
  readiness: Readiness
  /** Whether the "or" of the rule was accepted, which is asked next to the rule. */
  groupsAccepted: boolean
}>()
const emit = defineEmits<{ approve: [decision: Decision]; change: []; restart: [] }>()

const gapsAccepted = ref(false)
// What was accepted for the old rule says nothing about an edited one.
watch(() => props.gaps, () => (gapsAccepted.value = false))

const selectsEveryone = computed(() => hasNoConditions(props.rule))
const everyoneAccepted = ref(false)
watch(selectsEveryone, () => (everyoneAccepted.value = false))

const fallbacksAccepted = ref<string[]>([])
const recipients = computed(() =>
  assignTexts(props.audience, props.mainLanguage, props.textLanguages, fallbacksAccepted.value),
)
/** Languages that need a text and have none, whether that is accepted or not. */
const missingLanguages = computed(() =>
  planLanguages(props.audience, props.mainLanguage).filter((language) => !props.textLanguages.includes(language)),
)
const mainMissing = computed(() => !props.textLanguages.includes(props.mainLanguage))
// What was accepted for one audience or text says nothing about another one.
watch(() => missingLanguages.value.join(), () => (fallbacksAccepted.value = []))

const mustDecide = computed(
  () =>
    (props.gaps.length > 0 && !gapsAccepted.value) ||
    (selectsEveryone.value && !everyoneAccepted.value) ||
    recipients.value.some((group) => group.gets === undefined) ||
    props.missingVariants.length > 0,
)

const { counts, failed: countFailed } = useVariantCounts(() => (props.approved ? undefined : props.saved))
const variantRows = computed(() =>
  (['a', 'b'] as const).map((variant) => {
    const count = counts.value?.[variant]
    const show = (value?: number) => (value === undefined ? '…' : formatNumber(value))
    return { variant, people: show(count?.people), sms: show(count?.sms), email: show(count?.email) }
  }),
)
const emptyVariant = computed(() => (['a', 'b'] as const).find((variant) => counts.value?.[variant].people === 0))

const start = ref<string>()
const startProblem = ref<string>()
watch(start, () => {
  startProblem.value = undefined
  emit('change')
})

/** The time may have passed while the page was open, so it is checked now. */
function approve() {
  startProblem.value = start.value === undefined ? undefined : findStartProblem(start.value, Date.now())
  if (startProblem.value === undefined) {
    const scheduledAt = start.value === undefined ? null : new Date(fromTurkeyClock(start.value)).toISOString()
    emit('approve', { gapsAccepted: gapsAccepted.value, everyoneAccepted: everyoneAccepted.value, groupsAccepted: props.groupsAccepted, fallbacksAccepted: fallbacksAccepted.value, scheduledAt })
  }
}

const explanations: Record<Readiness, string> = {
  invalid: 'Onaylamak için metinlerdeki hataları düzeltin.',
  outdated: 'Onaylamak için “kontrol edin” yazan metinlere bakın.',
  failed: 'Onaylamak için önce yukarıdaki sorunu çözün.',
  brief_changed: 'Brief değişti. Onaylamak için hedef kitleyi yeniden bulun veya önceki brief’e dönün.',
  editing: 'Onaylamak için hedef kitledeki değişikliği uygulayın veya vazgeçin.',
  unclear_or: 'Onaylamak için hedef kitledeki “veya” sorusunu yanıtlayın.',
  busy: 'Kaydediliyor…',
  ready: 'Kaydedildi. Onaydan sonra hedef kitle ve metinler değiştirilemez.',
}
const status = computed(() => explanations[props.readiness])
</script>

<template>
  <section class="approval" aria-labelledby="approval-title">
    <template v-if="approved">
      <h2 id="approval-title" tabindex="-1">Kampanya onaylandı</h2>
      <p role="status">
        {{ formatNumber(approved.messages.sms) }} SMS ve {{ formatNumber(approved.messages.email) }} email kuyruğa alındı.
        <template v-if="approved.scheduled_at">Başlama saati: {{ formatDateTime(approved.scheduled_at) }} (Türkiye saati).</template>
      </p>
      <p v-if="approved.fallbacks_accepted.length > 0">
        Kendi dilinde metni olmayanlar ({{ approved.fallbacks_accepted.map(nameLanguage).join(', ') }}) ana dildeki metni alır.
      </p>
      <button type="button" @click="$emit('restart')">Yeni kampanya oluştur</button>
    </template>

    <template v-else>
      <h2 id="approval-title" tabindex="-1">Onay</h2>
      <p>
        Yaklaşık <strong>{{ formatNumber(audience.sms) }} kişiye SMS</strong>,
        <strong>{{ formatNumber(audience.email) }} kişiye email</strong> gönderilecek. Kesin sayı onay anında belirlenir.
      </p>
      <RecipientTable :groups="recipients" />
      <template v-if="angle !== ''">
        <ClosableNotice v-if="countFailed" :id="noticeId('count-failed', saved?.id ?? '')" tone="info">
          A ve B metnini kaçar kişinin alacağı hesaplanamadı. Bu, gönderimi etkilemez.
        </ClosableNotice>
        <VariantTable v-else caption="A/B testi: metinleri alacak kişiler" :angle="angle" :rows="variantRows" />
        <p class="status">
          Kimin hangi metni alacağı kampanyaya ve kişiye göre hesaplanır; aynı kişi SMS ve emailde aynı metni alır. Bölünme yaklaşık yarı
          yarıyadır, küçük kitlelerde belirgin biçimde kayabilir.
        </p>
        <ClosableNotice v-if="emptyVariant" :id="noticeId('empty-variant', saved?.id ?? '', emptyVariant, JSON.stringify(rule))" tone="attention">
          Bu kitle çok küçük: {{ emptyVariant.toUpperCase() }} metnini alacak kimse yok. Karşılaştırma yapılamaz.
        </ClosableNotice>
        <p v-if="missingVariants.length > 0" class="notice notice-warning">
          B metni ({{ nameAngle(angle) }}) şu dillerde eksik: {{ missingVariants.map(nameLanguage).join(', ') }}. Onaylamak için yukarıdan eksik
          metni yazdırın veya B’yi kaldırın.
        </p>
      </template>
      <div v-for="language in missingLanguages" :key="language" class="notice notice-warning gaps">
        <p>{{ nameLanguage(language) }} metin yok. Yukarıdan yazdırabilirsiniz.</p>
        <label v-if="!mainMissing">
          <input v-model="fallbacksAccepted" type="checkbox" :value="language" />
          Bu kişilere {{ nameLanguage(mainLanguage) }} metnin gitmesini kabul ediyorum.
        </label>
      </div>
      <div v-if="gaps.length > 0" class="notice notice-warning gaps">
        <p>Brief’in şu kısmı tam karşılanamadı:</p>
        <GapList :gaps="gaps" :rule="rule" />
        <label>
          <input v-model="gapsAccepted" type="checkbox" />
          Bunu gördüm, bu kitleye gönderilmesini kabul ediyorum.
        </label>
      </div>
      <div v-if="selectsEveryone" class="notice notice-warning gaps">
        <p>
          Hedef kitlede hiç koşul yok: kampanya, izni olan <strong>bütün müşterilere</strong> gider. Brief’te bir koşul yazdıysanız hedef
          kitleyi düzenleyin.
        </p>
        <label>
          <input v-model="everyoneAccepted" type="checkbox" />
          Evet, herkese gönderilsin.
        </label>
      </div>
      <StartPicker v-model="start" />
      <p v-if="startProblem" class="notice notice-danger" role="alert">{{ startProblem }}</p>
      <p class="status" role="status">{{ status }}</p>
      <button type="button" :disabled="readiness !== 'ready' || mustDecide" @click="approve">
        {{ start === undefined ? 'Onayla ve gönder' : 'Onayla ve zamanla' }}
      </button>
    </template>
  </section>
</template>

<style scoped src="./ApprovalPanel.css"></style>
