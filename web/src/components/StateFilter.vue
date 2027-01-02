<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import { useTemplateRef } from 'vue'

import { campaignStates, type CampaignState } from '../campaign/summary.ts'
import CampaignStateLabel from './CampaignStateLabel.vue'

const chosen = defineModel<CampaignState[]>({ required: true })

function toggle(state: CampaignState) {
  chosen.value = campaignStates.filter((other) => chosen.value.includes(other) !== (other === state))
}

const choices = useTemplateRef('choices')

/** The browser closes it for a click elsewhere, but not for the tab key. */
function closeBehind({ currentTarget, relatedTarget }: FocusEvent) {
  if (relatedTarget instanceof Node && !(currentTarget as HTMLElement).contains(relatedTarget)) {
    choices.value?.hidePopover()
  }
}
</script>

<template>
  <div @focusout="closeBehind">
    <span id="state-filter-label" class="label">Durum</span>
    <button id="state-filter-opener" class="opener" type="button" popovertarget="state-filter" aria-labelledby="state-filter-label state-filter-opener">
      {{ chosen.length === 0 ? 'Hepsi' : `${chosen.length} seçili` }}
      <ChevronDown :size="16" aria-hidden="true" />
    </button>
    <div id="state-filter" ref="choices" class="choices" popover role="group" aria-labelledby="state-filter-label">
      <label v-for="state in campaignStates" :key="state">
        <input type="checkbox" :checked="chosen.includes(state)" @change="toggle(state)" />
        <CampaignStateLabel :state="state" />
      </label>
    </div>
  </div>
</template>

<style scoped src="./StateFilter.css"></style>
