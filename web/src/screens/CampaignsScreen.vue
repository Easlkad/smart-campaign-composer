<script setup lang="ts">
import { useCampaignList } from '../campaign/useCampaignList.ts'
import AppLink from '../components/AppLink.vue'
import CampaignRow from '../components/CampaignRow.vue'

const { campaigns, error, load } = useCampaignList()
</script>

<template>
  <main class="screen">
    <header>
      <h1>Kampanyalar</h1>
      <p class="intro">En yeni 50 kampanya. Açıp düzenleyebilir veya gönderim durumunu izleyebilirsiniz.</p>
    </header>

    <div v-if="error" class="notice notice-danger failure" role="alert">
      <p>{{ error }}</p>
      <button type="button" @click="load">Yeniden dene</button>
    </div>
    <p v-else-if="!campaigns" role="status">Kampanyalar yükleniyor…</p>
    <p v-else-if="campaigns.length === 0" class="card">
      Henüz kampanya yok. <AppLink :to="{ screen: 'compose' }">İlk kampanyayı oluşturun</AppLink>.
    </p>

    <ul v-if="campaigns && campaigns.length > 0" class="list">
      <li v-for="campaign in campaigns" :key="campaign.id">
        <CampaignRow :campaign="campaign" />
      </li>
    </ul>
  </main>
</template>

<style scoped src="./CampaignsScreen.css"></style>
