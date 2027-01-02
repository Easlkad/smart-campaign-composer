<script setup lang="ts">
import { computed } from 'vue'

import { groupCampaigns } from '../campaign/groups.ts'
import { useCampaignFilters } from '../campaign/useCampaignFilters.ts'
import { useCampaignList } from '../campaign/useCampaignList.ts'
import { useCreators } from '../campaign/useCreators.ts'
import ActiveCampaigns from '../components/ActiveCampaigns.vue'
import AppLink from '../components/AppLink.vue'
import CampaignFilterBar from '../components/CampaignFilterBar.vue'
import CampaignTable from '../components/CampaignTable.vue'
import PageHeader from '../components/PageHeader.vue'
import { pushRoute, replaceRoute } from '../navigation/navigation.ts'
import { campaignsRoute } from '../navigation/routes.ts'

const props = defineProps<{ title: string; search?: string }>()

const { filters, text, active, type, applyText, change, clear } = useCampaignFilters(() => props.search ?? '', {
  push: (search) => pushRoute(campaignsRoute(search)),
  replace: (search) => replaceRoute(campaignsRoute(search)),
})
const { creators, failed: creatorsFailed } = useCreators()

const { campaigns, error, load } = useCampaignList()
const groups = computed(() => groupCampaigns(campaigns.value ?? []))
</script>

<template>
  <main>
    <PageHeader :title="title">
      <AppLink class="button create" :to="{ screen: 'compose' }">Yeni kampanya</AppLink>
    </PageHeader>

    <CampaignFilterBar
      :filters="filters"
      :text="text"
      :active="active"
      :creators="creators"
      :creatorsFailed="creatorsFailed"
      @type="type"
      @search="applyText"
      @change="change"
      @clear="clear"
    />

    <div v-if="error" class="notice notice-danger failure" role="alert">
      <p>{{ error }}</p>
      <button type="button" @click="load">Yeniden dene</button>
    </div>
    <p v-else-if="!campaigns" class="content" role="status">Kampanyalar yükleniyor…</p>
    <p v-else-if="campaigns.length === 0" class="content">
      Henüz kampanya yok. <AppLink :to="{ screen: 'compose' }">İlk kampanyayı oluşturun</AppLink>.
    </p>

    <ActiveCampaigns v-if="groups.active.length > 0" :campaigns="groups.active" />
    <CampaignTable v-if="groups.requested.length > 0" title="Onay bekleyenler" :campaigns="groups.requested" />
    <CampaignTable v-if="groups.waiting.length > 0" title="Taslaklar ve zamanlananlar" :campaigns="groups.waiting" />
    <CampaignTable v-if="groups.past.length > 0" title="Geçmiş" :campaigns="groups.past" />
    <p v-if="campaigns && campaigns.length > 0" class="limit">En yeni 50 kampanya ve en uzun süredir onay bekleyen 50 kampanya gösterilir.</p>
  </main>
</template>

<style scoped src="./CampaignsScreen.css"></style>
