<script setup lang="ts">
import type { Group } from '../segment/rule.ts'
import ConditionList from './ConditionList.vue'

defineProps<{ groups: Group[] }>()
</script>

<template>
  <ol class="groups">
    <li v-for="(group, index) in groups" :key="index">
      <p v-if="index > 0" class="or">veya</p>
      <ConditionList class="group" :conditions="group.conditions" />
    </li>
  </ol>
</template>

<style scoped src="./GroupList.css"></style>
