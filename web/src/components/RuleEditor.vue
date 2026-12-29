<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'

import { errorMessage } from '../api/errorMessage.ts'
import { getVocabulary } from '../api/segments.ts'
import { conditionLabels } from '../segment/describeCondition.ts'
import type { Condition, Rule, Vocabulary } from '../segment/rule.ts'
import { findProblem, maxConditions, newCondition, toForm, toRule } from '../segment/ruleForm.ts'
import ConditionEditor from './ConditionEditor.vue'

const props = defineProps<{
  rule: Rule
  busy: boolean
  /** Why the last attempt to apply the rule failed. */
  error: string
}>()
const emit = defineEmits<{ apply: [rule: Rule]; cancel: [] }>()

const types = Object.keys(conditionLabels) as Condition['type'][]

const form = ref(toForm(props.rule))
const vocabulary = ref<Vocabulary>()
const loadError = ref('')
const problems = computed(() => form.value.map(findProblem))
const canApply = computed(
  () => !props.busy && vocabulary.value !== undefined && problems.value.every((problem) => problem === undefined),
)

onMounted(loadVocabulary)

async function loadVocabulary() {
  loadError.value = ''
  try {
    vocabulary.value = await getVocabulary()
  } catch (reason) {
    loadError.value = errorMessage(reason)
  }
}

function apply() {
  if (canApply.value) {
    emit('apply', toRule(form.value))
  }
}
</script>

<template>
  <form class="editor" novalidate @submit.prevent="apply">
    <p v-if="loadError" class="notice notice-danger" role="alert">
      {{ loadError }} <button type="button" @click="loadVocabulary">Yeniden dene</button>
    </p>
    <template v-if="vocabulary">
      <p class="hint">
        {{ form.length === 0 ? 'Koşul yokken bütün müşteriler seçilir.' : 'Müşteriler bütün koşullara uymalı.' }}
      </p>
      <ConditionEditor
        v-for="(condition, index) in form"
        :key="condition.id"
        v-model="form[index]!"
        :vocabulary="vocabulary"
        :problem="problems[index]"
        @remove="form.splice(index, 1)"
      />
      <div v-if="form.length < maxConditions" class="add" role="group" aria-label="Koşul ekle">
        <button v-for="type in types" :key="type" class="secondary" type="button" @click="form.push(newCondition(type))">
          + {{ conditionLabels[type] }}
        </button>
      </div>
    </template>

    <p v-if="error" class="notice notice-danger" role="alert">{{ error }}</p>
    <div class="actions">
      <button type="submit" :disabled="!canApply">{{ busy ? 'Uygulanıyor…' : 'Uygula' }}</button>
      <button class="secondary" type="button" :disabled="busy" @click="emit('cancel')">Vazgeç</button>
    </div>
  </form>
</template>

<style scoped src="./RuleEditor.css"></style>
