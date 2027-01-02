<script setup lang="ts">
import { X } from '@lucide/vue'
import { computed } from 'vue'

import { conditionLabels, describeCondition } from '../segment/describeCondition.ts'
import type { Vocabulary } from '../segment/rule.ts'
import { formToCondition, hasCategory, hasPeriod, usesMax, usesMin, type ConditionForm } from '../segment/ruleForm.ts'

const props = defineProps<{
  vocabulary: Vocabulary
  problem?: string
  /** Whether another condition comes before it, which must be met as well. */
  joined: boolean
}>()
defineEmits<{ remove: [] }>()

const condition = defineModel<ConditionForm>({ required: true })

const units = { city: '', carts: 'kez', orders: 'kez', total_spent: 'TL', membership: 'gün' }
const questions = { city: '', carts: 'Kaç kez', orders: 'Kaç kez', total_spent: 'Ne kadar', membership: 'Ne kadar' }
const label = computed(() => conditionLabels[condition.value.type])
const unit = computed(() => units[condition.value.type])
/** The same words as in the summary, so that the fields and the rule can be compared. */
const meaning = computed(() => (props.problem ? '' : describeCondition(formToCondition(condition.value)).value))
</script>

<template>
  <fieldset class="condition">
    <legend><span v-if="joined" class="and">ve</span> {{ label }}</legend>
    <p v-if="meaning" class="meaning">{{ meaning }}</p>

    <div v-if="condition.type === 'city'" class="fields">
      <label v-for="city in vocabulary.cities" :key="city" class="city">
        <input v-model="condition.cities" type="checkbox" :value="city" />
        {{ city }}
      </label>
    </div>

    <div v-else class="fields">
      <label v-if="hasPeriod(condition)">
        Son kaç gün
        <input v-model.number="condition.withinDays" type="number" min="1" />
      </label>
      <label>
        {{ questions[condition.type] }}
        <select v-model="condition.comparison">
          <option value="at_least">En az</option>
          <option value="at_most">En fazla</option>
          <option value="between">İki değer arasında</option>
          <option v-if="hasCategory(condition)" value="none">Hiç</option>
        </select>
      </label>
      <label v-if="usesMin(condition)">
        En az ({{ unit }})
        <input v-model.number="condition.min" type="number" min="0" />
      </label>
      <label v-if="usesMax(condition)">
        En fazla ({{ unit }})
        <input v-model.number="condition.max" type="number" min="0" />
      </label>
      <label v-if="hasCategory(condition)">
        Kategori
        <select v-model="condition.category">
          <option value="">Tüm kategoriler</option>
          <option v-for="category in vocabulary.categories" :key="category">{{ category }}</option>
        </select>
      </label>
    </div>

    <p v-if="problem" class="problem" role="alert">{{ problem }}</p>
    <button class="remove" type="button" :aria-label="`${label} koşulunu sil`" title="Koşulu sil" @click="$emit('remove')">
      <X class="icon" :size="18" aria-hidden="true" />
    </button>
  </fieldset>
</template>

<style scoped src="./ConditionEditor.css"></style>
