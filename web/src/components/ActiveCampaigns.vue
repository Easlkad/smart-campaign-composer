<script setup lang="ts">
import { stateOf, type CampaignSummary } from '../campaign/summary.ts'
import { formatNumber } from '../format.ts'
import AppLink from './AppLink.vue'
import CampaignStateLabel from './CampaignStateLabel.vue'

/** The campaigns whose messages are going out right now. */
defineProps<{ campaigns: CampaignSummary[] }>()
</script>

<template>
  <section class="active" aria-labelledby="active-title">
    <h2 id="active-title" tabindex="-1">Şu an gönderilenler</h2>
    <ul>
      <li v-for="campaign in campaigns" :key="campaign.id">
        <AppLink class="campaign" :to="{ screen: 'campaign', id: campaign.id }">
          <CampaignStateLabel :state="stateOf(campaign)" />
          <span class="brief">{{ campaign.brief }}</span>
          <span class="count">
            <strong>{{ formatNumber(campaign.sent) }}</strong> / {{ formatNumber(campaign.messages) }} mesaj gönderildi
          </span>
          <progress :value="campaign.sent" :max="campaign.messages || 1" aria-hidden="true" />
        </AppLink>
      </li>
    </ul>
  </section>
</template>

<style scoped src="./ActiveCampaigns.css"></style>
