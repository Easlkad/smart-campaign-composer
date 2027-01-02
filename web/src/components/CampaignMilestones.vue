<script setup lang="ts">
import { computed } from 'vue'

import type { Campaign } from '../campaign/campaign.ts'
import { listMilestones } from '../campaign/milestones.ts'
import type { Progress } from '../progress/progress.ts'

const props = defineProps<{ campaign: Campaign; progress?: Progress }>()

const milestones = computed(() => listMilestones(props.campaign, props.progress))
</script>

<template>
  <section class="milestones" aria-label="İşlem özeti">
    <dl>
      <div v-for="{ label, value, detail } in milestones" :key="label">
        <dt>{{ label }}</dt>
        <dd>
          {{ value }} <span>{{ detail }}</span>
        </dd>
      </div>
    </dl>
  </section>
</template>

<style scoped src="./CampaignMilestones.css"></style>
