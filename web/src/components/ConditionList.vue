<script setup lang="ts">
import { computed } from 'vue'

import { describeCondition } from '../segment/describeCondition.ts'
import type { Condition } from '../segment/rule.ts'

const props = defineProps<{ conditions: Condition[] }>()

const descriptions = computed(() => props.conditions.map(describeCondition))
</script>

<template>
  <dl>
    <div v-for="({ label, value }, index) in descriptions" :key="index" class="condition">
      <dt>{{ label }}</dt>
      <dd>{{ value }}</dd>
    </div>
  </dl>
</template>

<style scoped src="./ConditionList.css"></style>
