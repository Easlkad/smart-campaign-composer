<script setup lang="ts">
import { computed } from 'vue'

import { describeGap } from '../segment/describeGap.ts'
import type { Gap, Rule } from '../segment/rule.ts'

const props = defineProps<{
  gaps: Gap[]
  rule: Rule
  /** Only says who gets the message, for a place where the reasons are on the screen already. */
  short?: boolean
}>()

const descriptions = computed(() => props.gaps.map((gap) => describeGap(gap, props.rule)))
</script>

<template>
  <ul class="gaps">
    <li v-for="({ quote, reason, replacement, effect }, index) in descriptions" :key="index">
      <strong>“{{ quote }}”</strong>
      <p>
        <template v-if="!short">{{ reason }} {{ replacement }}</template>
        {{ effect }}
      </p>
    </li>
  </ul>
</template>

<style scoped src="./GapList.css"></style>
