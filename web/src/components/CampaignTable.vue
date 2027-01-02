<script setup lang="ts">
import { stateOf, type CampaignSummary } from '../campaign/summary.ts'
import { formatDateTime, formatNumber } from '../format.ts'
import AppLink from './AppLink.vue'
import CampaignStateLabel from './CampaignStateLabel.vue'

defineProps<{ title: string; campaigns: CampaignSummary[] }>()
</script>

<template>
  <div class="frame">
    <table class="campaigns">
      <caption><h2 tabindex="-1">{{ title }}</h2></caption>
      <thead>
        <tr>
          <th class="brief-column" scope="col">Brief</th>
          <th scope="col">Durum</th>
          <th scope="col">Oluşturulma</th>
          <th class="number" scope="col">Gönderilen mesaj</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="campaign in campaigns" :key="campaign.id">
          <th scope="row">
            <AppLink class="brief" :to="{ screen: 'campaign', id: campaign.id }">{{ campaign.brief }}</AppLink>
          </th>
          <td>
            <CampaignStateLabel :state="stateOf(campaign)" />
            <p v-if="stateOf(campaign) === 'scheduled'" class="start">{{ formatDateTime(campaign.scheduled_at!) }}</p>
            <p v-else-if="stateOf(campaign) === 'requested'" class="start">{{ formatDateTime(campaign.approval_requested_at!) }}</p>
          </td>
          <td class="created"><span class="heading">Oluşturulma: </span>{{ formatDateTime(campaign.created_at) }}<span v-if="campaign.created_by" class="creator">{{ campaign.created_by.name }}</span></td>
          <td class="number">
            <template v-if="stateOf(campaign) === 'declined'">Gönderilmeyecek</template>
            <template v-else-if="stateOf(campaign) === 'draft' || stateOf(campaign) === 'requested'">Henüz yok</template>
            <template v-else-if="stateOf(campaign) === 'scheduled'"><b>{{ formatNumber(campaign.messages) }}</b> planlandı</template>
            <template v-else><b>{{ formatNumber(campaign.sent) }}</b> / {{ formatNumber(campaign.messages) }}<span class="heading"> gönderildi</span></template>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped src="./CampaignTable.css"></style>
