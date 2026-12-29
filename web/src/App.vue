<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'

import { getInfo } from './api/info.ts'
import { readCampaignID, writeCampaignID } from './campaign/address.ts'
import { findReadiness } from './campaign/readiness.ts'
import { useCampaign } from './campaign/useCampaign.ts'
import ApprovalPanel from './components/ApprovalPanel.vue'
import BriefForm from './components/BriefForm.vue'
import ContentEditor from './components/ContentEditor.vue'
import MessagePreview from './components/MessagePreview.vue'
import ProgressPanel from './components/ProgressPanel.vue'
import SaveError from './components/SaveError.vue'
import SegmentSummary from './components/SegmentSummary.vue'
import type { FieldName } from './content/content.ts'
import { useContentDraft } from './content/useContentDraft.ts'
import { findObstacle } from './segment/obstacle.ts'
import type { Rule } from './segment/rule.ts'
import { useSegmentProposal } from './segment/useSegmentProposal.ts'

const segment = useSegmentProposal()
const content = useContentDraft()
const campaign = useCampaign()
const { proposal } = segment
const { phase } = content
const { saved, approved } = campaign

const brief = ref('')
const usesMock = ref(false)
const obstacle = computed(() => (proposal.value && !approved.value ? findObstacle(proposal.value) : undefined))
const briefChanged = computed(
  () => proposal.value !== undefined && !approved.value && brief.value.trim() !== segment.brief.value.trim(),
)
const readiness = computed(() =>
  findReadiness({
    review: content.review.value,
    upToDate: campaign.upToDate.value,
    failed: campaign.error.value !== '' || content.error.value !== '',
    editing: segment.editing.value,
    briefChanged: briefChanged.value,
  }),
)

onMounted(() => {
  showMockNote()
  const id = readCampaignID()
  if (id !== null) {
    openCampaign(id)
  }
})

watch(() => saved.value?.id, writeCampaignID)

async function showMockNote() {
  try {
    usesMock.value = (await getInfo()).llm === 'mock'
  } catch {
    // The note is only a hint. A real problem shows up with the first brief.
  }
}

async function openCampaign(id: string) {
  if (!(await campaign.load(id)) || !saved.value) {
    return
  }
  const opened = saved.value
  brief.value = opened.brief
  await segment.restore(opened)
  if (proposal.value) {
    await content.restore({ brief: opened.brief, rule: opened.rule }, opened.content)
  }
}

function composeSegment() {
  if (mayDiscardEdits()) {
    content.clear()
    campaign.clear()
    segment.compose(brief.value)
  }
}

async function writeContent() {
  if (!proposal.value || !mayDiscardEdits()) {
    return
  }
  const { rule, unsupported } = proposal.value
  const origin = { brief: segment.brief.value, unsupported }
  if (!(await content.write({ brief: origin.brief, rule }))) {
    return
  }
  const draft = { rule, content: { ...content.texts.value } }
  if (saved.value) {
    campaign.saveSoon(draft)
  } else {
    campaign.create(origin, draft)
  }
}

async function applyRule(rule: Rule) {
  if (!(await segment.applyRule(rule)) || !proposal.value) {
    return
  }
  if (phase.value === 'editing') {
    campaign.changeOrigin({ brief: segment.brief.value, unsupported: proposal.value.unsupported })
    campaign.saveSoon({ rule, content: { ...content.texts.value } })
    content.changeRule(rule)
  }
}

function editContent(field: FieldName, text: string) {
  if (proposal.value) {
    content.edit(field, text)
    campaign.saveSoon({ rule: proposal.value.rule, content: { ...content.texts.value } })
  }
}

function retry() {
  const id = readCampaignID()
  if (phase.value === 'empty' && id !== null) {
    openCampaign(id)
  } else {
    campaign.retry({ mayApprove: !briefChanged.value })
  }
}

function restart() {
  brief.value = ''
  segment.clear()
  content.clear()
  campaign.clear()
}

function mayDiscardEdits(): boolean {
  return !content.edited.value || window.confirm('Yaptığınız düzenlemeler silinecek. Devam edilsin mi?')
}
</script>

<template>
  <main class="page">
    <header>
      <h1>Kampanya oluştur</h1>
      <p class="intro">Kime ne söylemek istediğinizi yazın, hedef kitleyi birlikte kontrol edelim.</p>
    </header>

    <p v-if="usesMock" class="notice notice-warning">
      Deneme modu: API anahtarı olmadığı için yalnızca birkaç Türkçe kalıp anlaşılıyor.
    </p>

    <BriefForm v-model="brief" :busy="segment.loading.value" :locked="approved" @submit="composeSegment" />
    <p v-if="segment.error.value" class="notice notice-danger" role="alert">{{ segment.error.value }}</p>

    <div v-if="briefChanged" class="notice notice-warning brief-changed" role="status">
      <p>Brief’i değiştirdiniz. Aşağıdaki hedef kitle ve mesajlar hâlâ önceki brief’e ait.</p>
      <button class="secondary" type="button" @click="brief = segment.brief.value">Önceki brief’e dön</button>
    </div>

    <template v-if="proposal">
      <SegmentSummary
        :proposal="proposal"
        :editable="!approved && phase !== 'writing'"
        :editing="segment.editing.value"
        :applying="segment.applying.value"
        :editError="segment.editError.value"
        @edit="segment.startEditing"
        @apply="applyRule"
        @cancel="segment.stopEditing"
      />
      <p v-if="obstacle" class="notice notice-danger">{{ obstacle }}</p>
      <button v-else-if="!approved" class="write" type="button" :disabled="phase === 'writing' || segment.editing.value || briefChanged" @click="writeContent">
        {{ phase === 'empty' ? 'Kitle doğru, mesajları yaz' : 'Mesajları baştan yaz' }}
      </button>
    </template>

    <p v-if="content.forOldRule.value && !approved" class="notice notice-warning" role="status">
      Bu metinler önceki hedef kitleye göre yazıldı. Kontrol edin veya mesajları baştan yazdırın.
    </p>
    <ContentEditor
      v-if="phase !== 'empty'"
      :texts="content.texts.value"
      :sizes="content.sizes.value"
      :review="content.review.value"
      :writing="phase === 'writing'"
      :locked="approved"
      @edit="editContent"
    />
    <MessagePreview
      v-if="content.previews.value.length > 0"
      :previews="content.previews.value"
      :outdated="content.review.value === undefined"
    />
    <p v-if="content.error.value" class="notice notice-danger" role="alert">{{ content.error.value }}</p>

    <SaveError
      v-if="campaign.error.value"
      :message="campaign.error.value"
      :outdated="campaign.outdated.value"
      @retry="retry"
      @reload="saved && openCampaign(saved.id)"
    />
    <ApprovalPanel
      v-if="proposal && phase === 'editing' && !obstacle"
      :audience="proposal.audience"
      :rule="proposal.rule"
      :gaps="proposal.unsupported"
      :approved="approved ? saved : undefined"
      :readiness="readiness"
      @approve="campaign.approve"
      @restart="restart"
    />
    <ProgressPanel v-if="approved && saved" :key="saved.id" :campaignID="saved.id" />
  </main>
</template>

<style scoped src="./App.css"></style>
