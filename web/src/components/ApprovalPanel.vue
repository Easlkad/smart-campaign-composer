<script setup lang="ts">
import { computed, ref, watch } from 'vue'

import type { ApprovalStep } from '../campaign/approvalStep.ts'
import type { Readiness } from '../campaign/readiness.ts'
import type { Campaign, Decision } from '../campaign/campaign.ts'
import { describePeople } from '../campaign/describePeople.ts'
import { findStartProblem, fromTurkeyClock } from '../campaign/schedule.ts'
import { formatNumber } from '../format.ts'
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
  /** Only whoever approves now has anything to decide. Everybody else sees what is left to decide. */
  step: ApprovalStep
  /** Whether the user may approve after a request. */
  canApprove: boolean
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
  /** The parts of the brief that have to be accepted as missing. */
  gaps: Gap[]
  readiness: Readiness
  /** Whether the "or" of the rule was accepted, which is asked next to the rule. */
  groupsAccepted: boolean
}>()
const emit = defineEmits<{ approve: [decision: Decision]; request: []; change: [] }>()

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

/** Nobody can accept this, so it is in the way of a request as well. */
const incomplete = computed(() => mainMissing.value || props.missingVariants.length > 0)
const mustDecide = computed(
  () =>
    (props.gaps.length > 0 && !gapsAccepted.value) ||
    (selectsEveryone.value && !everyoneAccepted.value) ||
    recipients.value.some((group) => group.gets === undefined),
)

const { counts, failed: countFailed } = useVariantCounts(() => props.saved)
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

const people = computed(() => (props.saved ? describePeople(props.saved) : ''))

const explanations: Record<Exclude<Readiness, 'ready'>, string> = {
  invalid: 'Onay için metinlerdeki hataları düzeltin.',
  outdated: 'Onay için “kontrol edin” yazan metinlere bakın.',
  failed: 'Onay için önce yukarıdaki sorunu çözün.',
  brief_changed: 'Brief değişti. Onay için hedef kitleyi yeniden bulun veya önceki brief’e dönün.',
  editing: 'Onay için hedef kitledeki değişikliği uygulayın veya vazgeçin.',
  unclear_or: 'Onay için hedef kitledeki “veya” sorusunu yanıtlayın.',
  busy: 'Kaydediliyor…',
}
const status = computed(() => {
  if (props.readiness !== 'ready') return explanations[props.readiness]
  if (incomplete.value) return 'Onay için eksik metinleri tamamlayın.'
  switch (props.step) {
    case 'approve':
      return 'Kaydedildi. Onaydan sonra hedef kitle ve metinler değiştirilemez.'
    case 'wait':
      return 'Onaya gönderildi. Bir onaylayıcı gönderim zamanını seçip onaylayacak.'
    case 'request':
      return props.canApprove
        ? 'Kaydedildi. Bu kampanyayı başkası oluşturdu ve onaya gönderilmedi. Hazırsa siz gönderin, ardından onaylayabilirsiniz.'
        : 'Kaydedildi. Hazırsa onaya gönderin. Gönderim zamanını onaylayıcı seçer.'
  }
})
</script>

<template>
  <section class="approval" aria-labelledby="approval-title">
    <h2 id="approval-title" tabindex="-1">{{ step === 'approve' ? 'Onay' : 'Onay özeti' }}</h2>
    <p v-if="people" class="status people">{{ people }}</p>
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
        B metni ({{ nameAngle(angle) }}) şu dillerde eksik: {{ missingVariants.map(nameLanguage).join(', ') }}. Onay için yukarıdan eksik
        metni yazdırın veya B’yi kaldırın.
      </p>
    </template>
    <div v-for="language in missingLanguages" :key="language" class="notice notice-warning gaps">
      <p>{{ nameLanguage(language) }} metin yok. Yukarıdan yazdırabilirsiniz.</p>
      <p v-if="!mainMissing && step !== 'approve'" class="later">
        Yazdırmazsanız, bu kişilere {{ nameLanguage(mainLanguage) }} metnin gidip gitmeyeceğine onayda karar verilir.
      </p>
      <label v-else-if="!mainMissing">
        <input v-model="fallbacksAccepted" type="checkbox" :value="language" />
        Bu kişilere {{ nameLanguage(mainLanguage) }} metnin gitmesini kabul ediyorum.
      </label>
    </div>
    <div v-if="gaps.length > 0" class="notice notice-warning gaps">
      <p>Brief’in şu kısmı tam karşılanamadı:</p>
      <GapList :gaps="gaps" :rule="rule" short />
      <p v-if="step !== 'approve'" class="later">Böyle gönderilip gönderilmeyeceğine onayda karar verilir.</p>
      <label v-else>
        <input v-model="gapsAccepted" type="checkbox" />
        Bunu gördüm, bu kitleye gönderilmesini kabul ediyorum.
      </label>
    </div>
    <div v-if="selectsEveryone" class="notice notice-warning gaps">
      <p>
        Hedef kitlede hiç koşul yok: kampanya, izni olan <strong>bütün müşterilere</strong> gider. Brief’te bir koşul yazdıysanız hedef
        kitleyi düzenleyin.
      </p>
      <p v-if="step !== 'approve'" class="later">Herkese gönderilip gönderilmeyeceğine onayda karar verilir.</p>
      <label v-else>
        <input v-model="everyoneAccepted" type="checkbox" />
        Evet, herkese gönderilsin.
      </label>
    </div>
    <StartPicker v-if="step === 'approve'" v-model="start" />
    <p v-if="startProblem" class="notice notice-danger" role="alert">{{ startProblem }}</p>
    <p id="approval-status" class="status" role="status">{{ status }}</p>
    <button v-if="step === 'request'" type="button" :disabled="readiness !== 'ready' || incomplete" aria-describedby="approval-status" @click="emit('request')">
      Onaya gönder
    </button>
    <button v-else-if="step === 'approve'" type="button" :disabled="readiness !== 'ready' || incomplete || mustDecide" aria-describedby="approval-status" @click="approve">
      {{ start === undefined ? 'Onayla ve gönder' : 'Onayla ve zamanla' }}
    </button>
  </section>
</template>

<style scoped src="./ApprovalPanel.css"></style>
