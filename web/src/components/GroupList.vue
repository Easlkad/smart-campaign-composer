<script setup lang="ts">
import { formatNumber } from '../format.ts'
import type { Group } from '../segment/rule.ts'
import ConditionList from './ConditionList.vue'

defineProps<{
  groups: Group[]
  /** How many customers each group selects, once that is known. */
  sizes?: number[]
}>()
</script>

<template>
  <ol class="groups">
    <li v-for="(group, index) in groups" :key="index">
      <p v-if="index > 0" class="or">veya</p>
      <ConditionList class="group" :conditions="group.conditions" />
      <p v-if="sizes" class="size">{{ formatNumber(sizes[index] ?? 0) }} kişi</p>
    </li>
  </ol>
</template>

<style scoped src="./GroupList.css"></style>
