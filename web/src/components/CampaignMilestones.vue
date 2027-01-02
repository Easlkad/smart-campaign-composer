<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import { computed, ref } from 'vue'

import type { Campaign } from '../campaign/campaign.ts'
import { listMilestones } from '../campaign/milestones.ts'
import type { Restoring } from '../history/restore.ts'
import type { Progress } from '../progress/progress.ts'
import CampaignHistory from './CampaignHistory.vue'

const props = defineProps<{ campaign: Campaign; progress?: Progress; restore?: Restoring }>()

const milestones = computed(() => listMilestones(props.campaign, props.progress))
/** Closed until somebody asks, so that most visits do not load it. */
const open = ref(false)
</script>

<template>
  <section class="milestones" aria-label="İşlem özeti">
    <div class="row">
      <dl>
        <div v-for="{ label, value, detail } in milestones" :key="label">
          <dt>{{ label }}</dt>
          <dd>
            {{ value }} <span>{{ detail }}</span>
          </dd>
        </div>
      </dl>
      <button class="toggle" type="button" :aria-expanded="open" @click="open = !open">
        Geçmiş
        <ChevronDown class="arrow" :size="16" aria-hidden="true" />
      </button>
    </div>
  </section>
  <CampaignHistory v-if="open" :key="campaign.id" :campaign="campaign" :restore="restore" />
</template>

<style scoped src="./CampaignMilestones.css"></style>
