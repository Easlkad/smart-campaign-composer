<script setup lang="ts">
import { computed } from 'vue'

import { describeGap } from '../segment/describeGap.ts'
import type { Gap, Rule } from '../segment/rule.ts'

const props = defineProps<{ gaps: Gap[]; rule: Rule }>()

const descriptions = computed(() => props.gaps.map((gap) => describeGap(gap, props.rule)))
</script>

<template>
  <ul class="gaps">
    <li v-for="({ quote, reason, effect }, index) in descriptions" :key="index">
      <strong>“{{ quote }}”</strong>
      <p>{{ reason }} {{ effect }}</p>
    </li>
  </ul>
</template>

<style scoped src="./GapList.css"></style>
