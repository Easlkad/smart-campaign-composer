<script setup lang="ts">
import { computed, nextTick, onMounted, ref, shallowRef, watch } from 'vue'

import { describeRefusal } from '../api/errorMessage.ts'
import { getInfo, type Info } from '../api/info.ts'
import type { SegmentProposal } from '../api/segments.ts'
import { findApprovalStep, isRequested } from '../campaign/approvalStep.ts'
import type { Campaign, Draft, ReplaceResult, StoredInstruction } from '../campaign/campaign.ts'
import { findReadiness } from '../campaign/readiness.ts'
import { useCampaign } from '../campaign/useCampaign.ts'
import ApprovalPanel from '../components/ApprovalPanel.vue'
import AudienceNumbers from '../components/AudienceNumbers.vue'
import BriefForm from '../components/BriefForm.vue'
import CampaignEdit from '../components/CampaignEdit.vue'
import CampaignMilestones from '../components/CampaignMilestones.vue'
import CampaignStateLabel from '../components/CampaignStateLabel.vue'
import ClosableNotice from '../components/ClosableNotice.vue'
import ContentEditor from '../components/ContentEditor.vue'
import HiddenNotices from '../components/HiddenNotices.vue'
import MessageLanguages from '../components/MessageLanguages.vue'
import MessagePreview from '../components/MessagePreview.vue'
import PageHeader from '../components/PageHeader.vue'
import ProgressPanel from '../components/ProgressPanel.vue'
import QuickEdit from '../components/QuickEdit.vue'
import ReadingQuestion from '../components/ReadingQuestion.vue'
import SaveError from '../components/SaveError.vue'
import SegmentSummary from '../components/SegmentSummary.vue'
import StoredInstructions from '../components/StoredInstructions.vue'
import type { FieldName } from '../content/content.ts'
import { planRewrite } from '../content/planRewrite.ts'
import { needsCheck } from '../content/textDraft.ts'
import type { Angle, Variant } from '../content/variants.ts'
import { useTexts } from '../content/useTexts.ts'
import type { EditPlace, EditRequest } from '../edits/edits.ts'
import { planTranslation } from '../edits/quickEdits.ts'
import { useEditProposal } from '../edits/useEditProposal.ts'
import type { Restoring } from '../history/restore.ts'
import { guardLeaving, replaceRoute } from '../navigation/navigation.ts'
import { formatDateTime } from '../format.ts'
import type { Progress } from '../progress/progress.ts'
import { findMissingVariants, findNewLanguages, nameLanguage, planLanguages } from '../segment/languages.ts'
import { findObstacle } from '../segment/obstacle.ts'
import { groupsOf, type LanguageAudience, type Reading, type Rule } from '../segment/rule.ts'
import { useReadings } from '../segment/useReadings.ts'
import { useSegmentProposal } from '../segment/useSegmentProposal.ts'
import { session } from '../session/session.ts'

const props = defineProps<{
  title: string
  /** The campaign of the address. A new campaign gets its ID when it is saved. */
  id?: string
}>()

const segment = useSegmentProposal()
const campaign = useCampaign()
const texts = useTexts(() => campaign.saved.value?.id)
const edit = useEditProposal()
const { proposal } = segment
const { states, current, writing, finished, angle } = texts
const { saved, approved } = campaign

/** The latest numbers of the sending, once there are any. */
const progress = shallowRef<Progress>()

const canApprove = computed(() => session.user.value?.can_approve === true)
const step = computed(() => findApprovalStep(session.user.value, saved.value))
const requested = computed(() => saved.value !== undefined && isRequested(saved.value))
/** An edit on this page has taken the request back. */
const requestLost = ref(false)
/** It changes its words instead of going away, or the fields would jump below the cursor. */
const requestWarning = computed(() => {
  if (campaign.requestInTheWay.value) return 'Kampanya siz düzenlerken onaya gönderildi. Son değişikliğiniz kaydedilmedi, sayfanın sonunda ne yapılacağını seçin.'
  if (requested.value) return 'Onay bekliyor. Metni değiştirirseniz onay talebi düşer.'
  return requestLost.value ? 'Onay talebi düştü. Hazır olunca yeniden onaya gönderin.' : ''
})
const brief = ref('')
const info = shallowRef<Info>()
/** The model has refused one of the texts, so this campaign ends here. */
const declined = computed(() => saved.value !== undefined && saved.value.declined !== '')
const locked = computed(() => approved.value || declined.value)
const refusal = computed(() =>
  saved.value?.declined ? `Bu kampanya onaylanamaz. ${describeRefusal(saved.value.declined)}` : texts.refusal.value,
)
const question = useReadings(() => (locked.value ? undefined : proposal.value?.rule))
/** A refusal has to be recorded, so texts are added only to a campaign that is saved. */
const mayWrite = computed(() => saved.value !== undefined || finished.value.length === 0)
/** The languages that somebody in the audience gets a text in. Nothing is written in another one. */
const neededLanguages = computed(() => (proposal.value ? planLanguages(proposal.value.audience, proposal.value.language) : []))
const rewrite = computed(() => planRewrite(states.value, neededLanguages.value))
const writeLabel = computed(() => {
  const count = rewrite.value.texts.length
  if (states.value.length === 0) return 'Kitle doğru, mesajları yaz'
  if (rewrite.value.onlyNeeded) return `Eski ve eksik metinleri yaz (${count})`
  return count === states.value.filter((state) => neededLanguages.value.includes(state.language)).length ? 'Mesajları baştan yaz' : `Düzenlenmemiş metinleri yeniden yaz (${count})`
})
const obstacle = computed(() => (proposal.value && !approved.value ? findObstacle(proposal.value) : undefined))
const briefChanged = computed(
  () => proposal.value !== undefined && !approved.value && brief.value.trim() !== segment.brief.value.trim(),
)
/** The languages with text A, which decides who is written to in which language. */
const textLanguages = computed(() => languagesOf('a'))
const missingVariants = computed(() =>
  angle.value === '' || !proposal.value
    ? []
    : findMissingVariants(proposal.value.audience, proposal.value.language, textLanguages.value, languagesOf('b')),
)
const readiness = computed(() =>
  findReadiness({
    reviews: finished.value.map((state) => state.review),
    writing: writing.value,
    outdated: finished.value.some(needsCheck),
    upToDate: campaign.upToDate.value,
    failed: campaign.error.value !== '' || finished.value.some((state) => state.error !== '' && state.review === undefined),
    editing: segment.editing.value,
    // The answer is a part of the approval, so nobody else can give it for good.
    unclearOr: step.value === 'approve' && question.unanswered.value,
    briefChanged: briefChanged.value,
  }),
)

/** What came into the audience with the last edit of the rule, until the marketer has decided about it. */
const arrived = shallowRef<LanguageAudience[]>([])

const textCount = computed(() => {
  const languages = neededLanguages.value.length
  return angle.value === '' ? languages : 2 * languages
})

const canDecide = computed(() => proposal.value !== undefined && finished.value.length > 0 && !obstacle.value && !locked.value)
const saveStatus = computed(() => {
  if (locked.value) return ''
  if (campaign.unsaved.value === undefined) return saved.value ? 'Kaydedildi' : ''
  return campaign.error.value === '' ? 'Kaydediliyor…' : 'Kaydedilemedi'
})

/** Another draft is on its way. An edit would be sent after it, and bring the old one back. */
const replacing = ref(false)
const restoreObstacle = computed(() => {
  if (edit.open.value) return 'Önce açık öneriyi kabul edin veya vazgeçin.'
  if (writing.value) return 'Metin yazılırken eski sürüme dönülemez. Bitmesini bekleyin.'
  if (segment.editing.value) return 'Hedef kitledeki düzenlemeniz kaybolmasın diye önce onu uygulayın veya vazgeçin.'
  return briefChanged.value ? 'Brief’teki değişikliğiniz kaybolmasın diye önce kitleyi yeniden bulun veya vazgeçin.' : ''
})
const editObstacle = computed(() => {
  if (writing.value) return 'Metin yazılırken öneri istenemez. Bitmesini bekleyin.'
  if (segment.editing.value || segment.applying.value) return 'Öneri istemek için önce hedef kitledeki düzenlemenizi uygulayın veya vazgeçin.'
  return briefChanged.value ? 'Brief değişti. Öneri istemek için kitleyi yeniden bulun veya vazgeçin.' : ''
})
/** An open proposal stands among the texts, so only what is around it can be locked. */
const openInEditor = computed(() => edit.open.value && edit.place.value !== 'campaign')
const pageLocked = computed(() => (edit.open.value ? !openInEditor.value : replacing.value))
const translation = computed(() => (current.value && proposal.value ? planTranslation(states.value, current.value.language, proposal.value.language) : undefined))
/** What every place for instructions has to know. */
const editState = computed(() => ({
  edit, obstacle: editObstacle.value, requested: requested.value, accepting: replacing.value, outdated: campaign.outdated.value, accepted: acceptedVersion.value,
}))
/** The version that the last accepted proposal has become. */
const acceptedVersion = ref<number>()
const restore = computed<Restoring | undefined>(() =>
  locked.value ? undefined : { obstacle: restoreObstacle.value, requested: requested.value, outdated: campaign.outdated.value, prepare: campaign.refresh, run: restoreVersion, reload },
)

onMounted(() => {
  loadInfo()
  if (props.id !== undefined) {
    openCampaign(props.id)
  }
})

watch(() => saved.value?.id, (id) => {
  if (id !== undefined && id !== props.id) {
    replaceRoute({ screen: 'campaign', id })
  }
})

guardLeaving(() => !hasUnfinishedWork() || window.confirm('Bu sayfada yarım kalan iş kaybolacak. Devam edilsin mi?'), finishSaving)

function languagesOf(variant: 'a' | 'b'): string[] {
  return finished.value.filter((state) => state.variant === variant).map((state) => state.language)
}

function copyDraft({ rule, languages }: SegmentProposal): Draft {
  return { rule, languages, texts: texts.copyTexts(), angle_b: angle.value, instructions: saved.value && texts.instructions.value }
}

/** Edits of a saved campaign are safe: they are still sent after leaving. */
function hasUnfinishedWork(): boolean {
  if (approved.value) {
    return false
  }
  const neverSaved = saved.value === undefined && brief.value.trim() !== ''
  const saveFailed = campaign.unsaved.value !== undefined && campaign.error.value !== ''
  return neverSaved || saveFailed || briefChanged.value || segment.editing.value || writing.value || edit.open.value
}

async function finishSaving(): Promise<boolean> {
  const acceptedLoss = hasUnfinishedWork() // The guard has asked before.
  return (await campaign.saveNow()) || acceptedLoss
}

// Every edit is saved by itself, so nobody has pressed a button that would say so.
watch(saved, async (now, before) => {
  if (now === undefined || now.id !== before?.id) {
    requestLost.value = false
  } else if (isRequested(now) && !isRequested(before)) {
    requestLost.value = false
    await nextTick()
    if (document.activeElement === document.body) { // The button is gone.
      document.getElementById('approval-title')?.focus({ preventScroll: true })
    }
  } else if (isRequested(before) && !isRequested(now) && now.approved_at === null) {
    requestLost.value = true
  }
})

// The approval takes its panel away, and what counts from now on is at the top.
watch(saved, async (now, before) => {
  if (now?.approved_at && before?.approved_at === null) {
    await nextTick()
    showPanel('progress-title')
    window.scrollTo(0, 0)
  }
})

function showPanel(titleId: string) {
  const heading = document.getElementById(titleId)
  heading?.scrollIntoView()
  heading?.focus({ preventScroll: true })
}

async function loadInfo() {
  try {
    info.value = await getInfo()
  } catch {
    // The note and the examples only help. A real problem shows up with the first brief.
  }
}

async function openCampaign(id: string) {
  edit.close()
  acceptedVersion.value = undefined
  if (!(await campaign.load(id)) || !saved.value) {
    return
  }
  brief.value = saved.value.brief
  await segment.restore(saved.value)
  await showTexts(saved.value)
}

async function showTexts(opened: Campaign) {
  arrived.value = []
  if (proposal.value) {
    // A closed campaign gets no more texts, whoever its customers are by now.
    const languages = locked.value ? [] : planLanguages(proposal.value.audience, opened.language)
    await texts.restore({ brief: opened.brief, rule: opened.rule, main_language: opened.language, languages: opened.languages, instructions: opened.instructions ?? [] }, { texts: opened.texts, angle: opened.angle_b }, languages)
  }
}

function restoreVersion(version: number): Promise<ReplaceResult> {
  acceptedVersion.value = undefined
  return replaceDraft(() => campaign.restore(version))
}

/** The only way to ask for a proposal, whether the instruction was typed or comes from a button. */
function askForEdit(request: EditRequest, place: EditPlace = 'campaign') {
  acceptedVersion.value = undefined
  return edit.ask(request, async () => (await campaign.refresh()) || saved.value!, place)
}

async function acceptEdit(proposalId: string) {
  const before = proposal.value?.audience
  const result = await replaceDraft(() => campaign.accept(proposalId))
  if (result.error) {
    edit.error.value = result.error
    return
  }
  if (edit.place.value === 'translation') edit.place.value = 'sms' // The text is there now, and the result is shown next to it.
  edit.close()
  acceptedVersion.value = saved.value?.version
  if (before && proposal.value) {
    arrived.value = findNewLanguages(before, proposal.value.audience, proposal.value.languages)
  }
}

/** What came of an instruction belongs to the text that it was given for. */
function selectText(chosen: { language?: string; variant?: Variant }) {
  texts.select(chosen)
  edit.close()
  acceptedVersion.value = undefined
}

async function replaceDraft(send: () => Promise<ReplaceResult>): Promise<ReplaceResult> {
  replacing.value = true
  try {
    const shown = current.value && { language: current.value.language, variant: current.value.variant }
    const result = await send()
    if (result.changed && saved.value) {
      await segment.replace(saved.value)
      if (proposal.value === undefined) texts.clear() // They belong to the version of before.
      const showing = showTexts(saved.value)
      if (shown && states.value.some((state) => state.language === shown.language && state.variant === shown.variant)) texts.select(shown)
      await showing
    }
    return result
  } finally {
    replacing.value = false
  }
}

/** What could not be saved is still on the screen, and would be gone. */
function reload() {
  const safe = campaign.unsaved.value === undefined
  if (saved.value && (safe || window.confirm('Kaydedilemeyen son değişikliğiniz silinecek. Saklamak isterseniz önce metni kopyalayın. Güncel hali açılsın mı?'))) {
    openCampaign(saved.value.id)
  }
}

function composeSegment() {
  if (mayDiscardEdits()) {
    texts.clear()
    campaign.clear()
    arrived.value = []
    replaceRoute({ screen: 'compose' })
    segment.compose(brief.value)
  }
}

function writeTexts() {
  if (states.value.length > 0) {
    saveAfter(texts.rewriteAll(neededLanguages.value))
  } else if (proposal.value) {
    const { rule, language, languages, audience } = proposal.value
    const task = { brief: segment.brief.value, rule, main_language: language, languages, instructions: saved.value?.instructions ?? [] }
    saveAfter(texts.writeAll(task, planLanguages(audience, language)))
  }
}

function writeText(language: string, variant: Variant) {
  const edited = states.value.some((state) => state.language === language && state.variant === variant && state.edited)
  if (!edited || window.confirm('Bu metindeki düzenlemeleriniz silinecek. Devam edilsin mi?')) {
    saveAfter(texts.write(language, variant))
  }
}

/** Saves what was written. Without a single text there is nothing to save. */
async function saveAfter(writingTexts: Promise<void>) {
  const before = proposal.value
  await writingTexts
  if (!before || proposal.value !== before) {
    return
  }
  if (texts.refusal.value && saved.value) {
    openCampaign(saved.value.id) // The server has closed it.
    return
  }
  if (finished.value.length === 0) {
    return
  }
  const draft = copyDraft(before)
  if (saved.value) {
    campaign.saveSoon(draft)
  } else {
    campaign.create({ brief: segment.brief.value, language: before.language, unsupported: before.unsupported }, draft)
  }
}

/** Returns whether the rule has replaced the old one. */
async function applyRule(rule: Rule): Promise<boolean> {
  const before = proposal.value?.audience
  if (!(await segment.applyRule(rule)) || !proposal.value) {
    return false
  }
  const { language, languages, unsupported, audience } = proposal.value
  arrived.value = before ? findNewLanguages(before, audience, languages) : []
  if (finished.value.length > 0) {
    campaign.changeOrigin({ brief: segment.brief.value, language, unsupported })
    campaign.saveSoon(copyDraft(proposal.value))
  }
  texts.changeRule(rule, planLanguages(audience, language))
  return true
}

function chooseLanguages(languages: string[]) {
  const lost = textLanguages.value.filter((language) => !languages.includes(language)).map(nameLanguage).join(', ')
  if (!proposal.value || (lost !== '' && !window.confirm(`Kampanyadan çıkarılacak metin: ${lost}. Bu sayfadan ayrılmadan dili yeniden seçerseniz geri gelir. Devam edilsin mi?`))) {
    return
  }
  segment.chooseLanguages(languages)
  arrived.value = arrived.value.filter((group) => !languages.includes(group.language))
  texts.changeLanguages(languages, planLanguages(proposal.value.audience, proposal.value.language))
  if (finished.value.length > 0) {
    campaign.saveSoon(copyDraft(proposal.value))
  }
}

function removeInstruction(instruction: StoredInstruction) {
  if (proposal.value) {
    texts.removeInstruction(instruction)
    campaign.saveSoon(copyDraft(proposal.value))
  }
}

function chooseReading(reading: Reading) {
  question.choose(reading, applyRule)
}

function editContent(field: FieldName, text: string) {
  if (proposal.value) {
    texts.edit(field, text)
    campaign.saveSoon(copyDraft(proposal.value))
  }
}

function confirmText() {
  if (proposal.value) {
    texts.confirm()
    campaign.saveSoon(copyDraft(proposal.value))
  }
}

function addVariant(chosen: Angle) {
  saveAfter(texts.addVariant(chosen, neededLanguages.value))
}

function removeVariant() {
  const edited = states.value.some((state) => state.variant === 'b' && state.edited)
  if (proposal.value && (!edited || window.confirm('B metnindeki düzenlemeler silinecek. Devam edilsin mi?'))) {
    texts.removeVariant()
    campaign.saveSoon(copyDraft(proposal.value))
  }
}

function retry() {
  if (states.value.length === 0 && props.id !== undefined) {
    openCampaign(props.id)
  } else {
    texts.checkAgain()
    campaign.retry(briefChanged.value || step.value === 'wait' ? undefined : step.value)
  }
}

function mayDiscardEdits(): boolean {
  return !states.value.some((state) => state.edited) || window.confirm('Yaptığınız düzenlemeler silinecek. Devam edilsin mi?')
}
</script>

<template>
  <main>
    <PageHeader :title="title">
      <div v-if="proposal" class="actions">
        <CampaignStateLabel v-if="!approved" :state="declined ? 'declined' : requested ? 'requested' : 'draft'" />
        <span v-if="saveStatus" class="save-status">{{ saveStatus }}</span>
        <button v-if="canDecide && !edit.open.value" class="secondary" type="button" @click="showPanel('approval-title')">{{ step === 'wait' ? 'Onay özeti' : 'Onaya geç' }}</button>
      </div>
    </PageHeader>
    <AudienceNumbers v-if="proposal" :audience="proposal.audience" prominent />
    <CampaignMilestones v-if="saved" :campaign="saved" :progress="progress" :restore="restore" />
    <CampaignEdit
      v-if="saved && proposal && !locked"
      :key="saved.id"
      :current="saved"
      v-bind="editState"
      @ask="askForEdit($event)"
      @accept="acceptEdit"
      @reload="reload"
    />
    <div class="frame" :inert="pageLocked">
      <div :class="{ split: current }">
        <div class="part">
          <div class="above" :inert="openInEditor">
            <ProgressPanel v-if="approved && saved" :key="saved.id" :campaign="saved" @progress="progress = $event" @stopped="campaign.replace" />

            <p v-if="requested && saved" class="notice notice-info">
              <strong>{{ saved.approval_requested_by?.name ?? 'Bir kullanıcı' }}</strong> bu kampanyayı onaya gönderdi ({{ formatDateTime(saved.approval_requested_at!) }}).
              Hedef kitleyi veya metinleri değiştirirseniz talep düşer ve yeniden göndermek gerekir.
            </p>
            <p v-else-if="requestLost" class="notice notice-warning" role="status">
              Kampanya değiştiği için onay talebi düştü. Hazır olunca yeniden onaya gönderin.
            </p>

            <p v-if="id === undefined" class="intro">Kime ne söylemek istediğinizi yazın, hedef kitleyi birlikte kontrol edelim.</p>

            <ClosableNotice v-if="info?.llm === 'mock' && !locked" id="mock" tone="info">
              Deneme modu: API anahtarı olmadığı için yalnızca birkaç Türkçe ve İngilizce kalıp anlaşılıyor. Brief kutusunun altındaki örneklerle başlayabilirsiniz.
            </ClosableNotice>

            <BriefForm v-model="brief" :examples="info?.examples ?? []" :busy="segment.loading.value" :locked="locked" :used="proposal && segment.brief.value" @submit="composeSegment" />
            <p v-if="segment.error.value" class="notice notice-danger" role="alert">{{ segment.error.value }}</p>

            <p v-if="briefChanged" class="notice notice-warning" role="status">
              Brief’i değiştirdiniz. Ekrandaki hedef kitle ve mesajlar hâlâ önceki brief’e ait. Kitleyi yeniden bulun veya vazgeçin.
            </p>

            <template v-if="proposal">
              <SegmentSummary
                :proposal="proposal"
                :editable="!locked && !writing"
                :editing="segment.editing.value"
                :applying="segment.applying.value"
                :editError="segment.editError.value"
                :requested="requested"
                @edit="segment.startEditing"
                @apply="applyRule"
                @cancel="segment.stopEditing"
                :groupSizes="question.current.value?.groups"
              >
                <ReadingQuestion
                  v-if="!locked && groupsOf(proposal.rule).length > 0"
                  :brief="segment.brief.value"
                  :readings="question.readings.value"
                  :current="question.current.value"
                  :accepted="question.accepted.value"
                  :failed="question.failed.value"
                  :busy="writing || segment.applying.value"
                  :error="segment.editError.value"
                  @choose="chooseReading"
                  @retry="question.load"
                />
              </SegmentSummary>
              <MessageLanguages
                :proposal="proposal"
                :offered="info?.languages"
                :written="textLanguages"
                :textCount="textCount"
                :arrived="arrived"
                :disabled="writing || segment.applying.value"
                :locked="locked"
                :requested="requested"
                @choose="chooseLanguages"
                @dismiss="arrived = []"
              />
              <StoredInstructions :instructions="texts.instructions.value" :testing="angle !== ''" :disabled="writing" :locked="locked" :requested="requested" @remove="removeInstruction" />
              <p v-if="obstacle" class="notice notice-danger">{{ obstacle }}</p>
              <button v-else-if="!locked && (states.length === 0 || rewrite.texts.length > 0)" class="write" :class="{ secondary: states.length > 0 && !rewrite.onlyNeeded }" type="button" :disabled="writing || !mayWrite || segment.editing.value || briefChanged || question.unanswered.value" @click="writeTexts">
                {{ writeLabel }}
              </button>
            </template>

            <p v-if="refusal" class="notice notice-danger" role="alert">{{ refusal }}</p>
            <div v-if="current && needsCheck(current) && !locked" class="notice notice-warning with-action" role="status">
              <p v-if="current.outdated">Bu metin önceki hedef kitleye göre yazıldı. Yeni kitle için doğru mu? Değilse düzenleyin veya yeniden yazdırın.</p>
              <p v-else>A metni yeniden yazıldı, düzenlediğiniz B metni korundu. B hâlâ A’dan farklı bir şey söylüyor mu?</p>
              <button class="secondary" type="button" :disabled="writing" @click="confirmText">Kontrol ettim, uygun</button>
            </div>
          </div>
          <ContentEditor
            v-if="current"
            :states="states"
            :current="current"
            :brief="segment.brief.value"
            :writing="writing"
            :mayWrite="mayWrite"
            :locked="locked"
            :requestWarning="requestWarning"
            @edit="editContent"
            :angle="angle"
            :trustedSites="info?.trusted_sites"
            @select="selectText"
            @write="writeText"
            @addVariant="addVariant"
            @removeVariant="removeVariant"
            :neededLanguages="neededLanguages"
            :paused="openInEditor"
          >
            <template v-if="saved && !locked" #suggest="{ channel }">
              <QuickEdit :place="channel" :channel="channel" :language="current.language" :variant="current.variant" :testing="angle !== ''" :current="saved" v-bind="editState" @ask="askForEdit($event, channel)" @accept="acceptEdit" @reload="reload" />
            </template>
            <template v-if="saved && !locked && translation" #missing>
              <QuickEdit place="translation" :language="current.language" :variant="current.variant" :testing="angle !== ''" :current="saved" v-bind="editState" @accept="acceptEdit" @reload="reload">
                <button class="secondary translate" type="button" :disabled="editObstacle !== ''" @click="askForEdit(translation, 'translation')">{{ nameLanguage(proposal!.language) }} metinden çevir</button>
                <p class="explanation">Yazmak brief’ten yeni metin üretir. Çevirmek, {{ nameLanguage(proposal!.language) }} metni sizin düzenlemelerinizle birlikte çevirir.</p>
              </QuickEdit>
            </template>
          </ContentEditor>
        </div>

        <aside v-if="current" class="part rail" :inert="openInEditor" aria-label="Mesajların önizlemesi">
          <div class="beside">
            <MessagePreview
              v-if="current.previews.length > 0"
              :key="current.language + current.variant"
              :previews="current.previews"
              :outdated="current.review === undefined"
            />
            <p v-else class="waiting">Önizleme, metin yazılınca burada görünür.</p>
          </div>
        </aside>

        <div class="part end" :inert="openInEditor">
          <HiddenNotices />
          <SaveError
            v-if="campaign.error.value"
            :message="campaign.error.value"
            :outdated="campaign.outdated.value"
            :endsRequest="campaign.requestInTheWay.value"
            @retry="retry"
            @reload="reload"
          />
          <ApprovalPanel
            v-if="proposal && canDecide"
            :step="step"
            :canApprove="canApprove"
            :audience="proposal.audience"
            :rule="proposal.rule"
            :mainLanguage="proposal.language"
            :textLanguages="textLanguages"
            :angle="angle"
            :missingVariants="missingVariants"
            :saved="saved"
            :gaps="proposal.unsupported"
            :readiness="readiness"
            :groupsAccepted="question.accepted.value"
            @approve="campaign.approve"
            @request="campaign.request"
            @change="campaign.changeDecision"
          />
        </div>
      </div>
    </div>
  </main>
</template>

<style scoped src="./ComposeScreen.css"></style>
