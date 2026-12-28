<script setup lang="ts">
import { onMounted, ref } from 'vue'

import { getInfo } from './api/info.ts'
import BriefForm from './components/BriefForm.vue'
import SegmentSummary from './components/SegmentSummary.vue'
import { useSegmentProposal } from './segment/useSegmentProposal.ts'

const { proposal, loading, error, compose } = useSegmentProposal()
const usesMock = ref(false)

onMounted(async () => {
  try {
    usesMock.value = (await getInfo()).llm === 'mock'
  } catch {
    // The note is only a hint. A real problem shows up with the first brief.
  }
})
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

    <BriefForm :busy="loading" @submit="compose" />

    <p v-if="error" class="notice notice-danger" role="alert">{{ error }}</p>
    <SegmentSummary v-if="proposal" :proposal="proposal" />
  </main>
</template>

<style scoped src="./App.css"></style>
