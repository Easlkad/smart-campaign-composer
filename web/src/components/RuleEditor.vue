<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'

import { errorMessage } from '../api/errorMessage.ts'
import { getVocabulary } from '../api/segments.ts'
import { formatNumber } from '../format.ts'
import { conditionLabels } from '../segment/describeCondition.ts'
import { groupsOf, type Audience, type Condition, type Rule, type Vocabulary } from '../segment/rule.ts'
import { findProblem, maxConditions, newCondition, toForm, toRule } from '../segment/ruleForm.ts'
import { describeChange } from '../segment/describeChange.ts'
import { useAudiencePreview, type PreviewPhase } from '../segment/useAudiencePreview.ts'
import AudienceNumbers from './AudienceNumbers.vue'
import ConditionEditor from './ConditionEditor.vue'
import GroupList from './GroupList.vue'

const props = defineProps<{
  rule: Rule
  /** The main language of the campaign. */
  language: string
  /** The customers of the rule before the edit. */
  audience: Audience
  busy: boolean
  /** Why the last attempt to apply the rule failed. */
  error: string
}>()
const emit = defineEmits<{ apply: [rule: Rule]; cancel: [] }>()

const types = Object.keys(conditionLabels) as Condition['type'][]

const form = ref(toForm(props.rule))
const groups = groupsOf(props.rule)
const roomForConditions = maxConditions - groups.flatMap((group) => group.conditions).length
const vocabulary = ref<Vocabulary>()
const loadError = ref('')
const problems = computed(() => form.value.map(findProblem))
const edited = computed(() => (problems.value.every((problem) => problem === undefined) ? toRule(form.value, groups) : undefined))
const canApply = computed(() => !props.busy && vocabulary.value !== undefined && edited.value !== undefined)

const { phase, audience: preview } = useAudiencePreview(() => edited.value, props.language, props.audience)
const hint = computed(() => {
  if (form.value.length > 0) {
    return 'Müşteriler bütün koşullara uymalı.'
  }
  return groups.length > 0 ? 'Bütün gruplar için geçerli bir koşul yok.' : 'Koşul yokken bütün müşteriler seçilir.'
})
const previewStatus = computed(() => {
  const before = formatNumber(props.audience.total)
  const texts: Record<PreviewPhase, string> = {
    unchanged: 'Koşulları değiştirdikçe kişi sayısı burada güncellenir.',
    counting: 'Sayılıyor…',
    counted: `Önceki kitle ${before} kişiydi, ${describeChange(props.audience.total, preview.value.total)}. Değişiklik, siz uygulayana kadar geçerli olmaz.`,
    invalid: 'Kişi sayısı, koşullardaki hata düzelince güncellenir.',
    failed: 'Bu kuralın kişi sayısı hesaplanamadı. Yine de uygulamayı deneyebilirsiniz.',
  }
  return texts[phase.value]
})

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
  if (canApply.value && edited.value) {
    emit('apply', edited.value)
  }
}
</script>

<template>
  <form class="editor" novalidate @submit.prevent="apply">
    <p v-if="loadError" class="notice notice-danger" role="alert">
      {{ loadError }} <button type="button" @click="loadVocabulary">Yeniden dene</button>
    </p>
    <template v-if="vocabulary">
      <p class="hint">{{ hint }}</p>
      <ConditionEditor
        v-for="(condition, index) in form"
        :key="condition.id"
        v-model="form[index]!"
        :vocabulary="vocabulary"
        :problem="problems[index]"
        @remove="form.splice(index, 1)"
      />
      <div v-if="form.length < roomForConditions" class="add" role="group" aria-label="Koşul ekle">
        <button v-for="type in types" :key="type" class="secondary" type="button" @click="form.push(newCondition(type))">
          + {{ conditionLabels[type] }}
        </button>
      </div>
      <template v-if="groups.length > 0">
        <p>ve ayrıca şunlardan en az birine uyanlar:</p>
        <GroupList :groups="groups" />
        <p class="hint">“Veya” ile bağlanan gruplar henüz burada değiştirilemez. Değiştirmek için brief’i düzenleyip hedef kitleyi yeniden bulun.</p>
      </template>
    </template>

    <div>
      <AudienceNumbers :audience="preview" :outdated="phase !== 'counted' && phase !== 'unchanged'" />
      <p class="hint" role="status">{{ previewStatus }}</p>
    </div>

    <p v-if="error" class="notice notice-danger" role="alert">{{ error }}</p>
    <div class="actions">
      <button type="submit" :disabled="!canApply">{{ busy ? 'Uygulanıyor…' : 'Uygula' }}</button>
      <button class="secondary" type="button" :disabled="busy" @click="emit('cancel')">Vazgeç</button>
    </div>
  </form>
</template>

<style scoped src="./RuleEditor.css"></style>
