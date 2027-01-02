<script setup lang="ts">
import { conditionLabels } from '../segment/describeCondition.ts'
import type { Condition, Vocabulary } from '../segment/rule.ts'
import { findProblem, newCondition, type ConditionForm } from '../segment/ruleForm.ts'
import ConditionEditor from './ConditionEditor.vue'

defineProps<{
  vocabulary: Vocabulary
  /** Names the list for the buttons that add to it. */
  label: string
  full: boolean
}>()

const conditions = defineModel<ConditionForm[]>({ required: true })

const types = Object.keys(conditionLabels) as Condition['type'][]
</script>

<template>
  <div class="conditions">
    <ConditionEditor
      v-for="(condition, index) in conditions"
      :key="condition.id"
      v-model="conditions[index]!"
      :vocabulary="vocabulary"
      :problem="findProblem(condition)"
      :joined="index > 0"
      @remove="conditions.splice(index, 1)"
    />
    <div v-if="!full" class="add" role="group" :aria-label="`${label}: koşul ekle`">
      <span class="hint" aria-hidden="true">Koşul ekle:</span>
      <button v-for="type in types" :key="type" class="type" type="button" @click="conditions.push(newCondition(type))">
        {{ conditionLabels[type] }}
      </button>
    </div>
  </div>
</template>

<style scoped src="./ConditionsEditor.css"></style>
