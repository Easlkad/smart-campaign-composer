<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'

import { readQuery, turnPage, writeFilters } from '../campaign/filters.ts'
import { groupCampaigns } from '../campaign/groups.ts'
import { useCampaignFilters } from '../campaign/useCampaignFilters.ts'
import { useCampaignList } from '../campaign/useCampaignList.ts'
import { useCreators } from '../campaign/useCreators.ts'
import ActiveCampaigns from '../components/ActiveCampaigns.vue'
import AppLink from '../components/AppLink.vue'
import CampaignFilterBar from '../components/CampaignFilterBar.vue'
import CampaignResults from '../components/CampaignResults.vue'
import CampaignTable from '../components/CampaignTable.vue'
import PageHeader from '../components/PageHeader.vue'
import { formatNumber } from '../format.ts'
import { pushRoute, replaceRoute } from '../navigation/navigation.ts'
import { campaignsRoute } from '../navigation/routes.ts'
import { useKeptFocus } from '../navigation/useKeptFocus.ts'

const props = defineProps<{ title: string; search?: string }>()

const search = computed(() => props.search ?? '')
const history = {
  push: (next: string) => pushRoute(campaignsRoute(next)),
  replace: (next: string) => replaceRoute(campaignsRoute(next)),
}
const { filters, text, active, type, applyText, change, clear } = useCampaignFilters(() => search.value, history)
const { creators, failed: creatorsFailed } = useCreators()

const { shown, error, loading, retry } = useCampaignList(
  () => readQuery(search.value),
  () => history.replace(writeFilters(filters.value)),
)
/** Read aloud, and on the screen only as long as there is nothing else to see. */
const status = computed(() => {
  if (loading.value) return 'Kampanyalar yükleniyor…'
  if (shown.value?.page) return `${formatNumber(shown.value.page.total)} kampanya bulundu`
  return shown.value?.campaigns.length ? 'Kampanyalar gruplar hâlinde gösteriliyor' : ''
})
const groups = computed(() => groupCampaigns(shown.value?.campaigns ?? []))

const results = useTemplateRef('results')
useKeptFocus(results, [shown, error], () => results.value?.querySelector<HTMLElement>('.failure button, h2') ?? document.getElementById('title'))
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

    <div ref="results">
      <div v-if="error" class="notice notice-danger failure" role="alert">
        <p>{{ error }}</p>
        <button type="button" :aria-disabled="loading" @click="loading || retry()">{{ loading ? 'Deneniyor…' : 'Yeniden dene' }}</button>
      </div>
      <p class="status" :class="{ quiet: shown || error }" role="status">{{ status }}</p>

      <div v-if="shown" class="list" :class="{ outdated: loading }" :aria-busy="loading">
        <p v-if="shown.campaigns.length === 0" class="content">
          <template v-if="shown.query">Bu filtrelere uyan kampanya yok. Filtreleri değiştirin veya temizleyin.</template>
          <template v-else>Henüz kampanya yok. <AppLink :to="{ screen: 'compose' }">İlk kampanyayı oluşturun</AppLink>.</template>
        </p>
        <CampaignResults v-else-if="shown.page" :page="shown.page" :busy="loading" @turn="(cursor) => history.push(turnPage(search, cursor))" />
        <template v-else>
          <ActiveCampaigns v-if="groups.active.length > 0" :campaigns="groups.active" />
          <CampaignTable v-if="groups.requested.length > 0" title="Onay bekleyenler" :campaigns="groups.requested" />
          <CampaignTable v-if="groups.waiting.length > 0" title="Taslaklar ve zamanlananlar" :campaigns="groups.waiting" />
          <CampaignTable v-if="groups.past.length > 0" title="Geçmiş" :campaigns="groups.past" />
          <p class="limit">
            En yeni 50 kampanya ve en uzun süredir onay bekleyen 50 kampanya gösterilir.
            <AppLink class="standalone" :to="campaignsRoute('view=all')">Bütün kampanyalar</AppLink>
          </p>
        </template>
      </div>
    </div>
  </main>
</template>

<style scoped src="./CampaignsScreen.css"></style>
