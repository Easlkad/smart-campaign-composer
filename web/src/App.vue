<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'

import { getInfo } from './api/info.ts'
import BriefForm from './components/BriefForm.vue'
import ContentEditor from './components/ContentEditor.vue'
import SegmentSummary from './components/SegmentSummary.vue'
import { useContentDraft } from './content/useContentDraft.ts'
import { findObstacle } from './segment/obstacle.ts'
import { useSegmentProposal } from './segment/useSegmentProposal.ts'

const segment = useSegmentProposal()
const content = useContentDraft()
const { proposal } = segment
const { phase } = content

const usesMock = ref(false)
const obstacle = computed(() => proposal.value && findObstacle(proposal.value))

onMounted(async () => {
  try {
    usesMock.value = (await getInfo()).llm === 'mock'
  } catch {
    // The note is only a hint. A real problem shows up with the first brief.
  }
})

function composeSegment(brief: string) {
  if (mayDiscardEdits()) {
    content.clear()
    segment.compose(brief)
  }
}

function writeContent() {
  if (proposal.value && mayDiscardEdits()) {
    content.write({ brief: segment.brief.value, rule: proposal.value.rule })
  }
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

    <BriefForm :busy="segment.loading.value" @submit="composeSegment" />
    <p v-if="segment.error.value" class="notice notice-danger" role="alert">{{ segment.error.value }}</p>

    <template v-if="proposal">
      <SegmentSummary :proposal="proposal" />
      <p v-if="obstacle" class="notice notice-danger">{{ obstacle }}</p>
      <button v-else class="write" type="button" :disabled="phase === 'writing'" @click="writeContent">
        {{ phase === 'empty' ? 'Kitle doğru, mesajları yaz' : 'Mesajları baştan yaz' }}
      </button>
    </template>

    <ContentEditor
      v-if="phase !== 'empty'"
      :texts="content.texts.value"
      :sizes="content.sizes.value"
      :review="content.review.value"
      :writing="phase === 'writing'"
      @edit="content.edit"
    />
    <p v-if="content.error.value" class="notice notice-danger" role="alert">{{ content.error.value }}</p>
  </main>
</template>

<style scoped src="./App.css"></style>
