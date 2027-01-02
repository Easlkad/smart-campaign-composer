<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'

import { errorMessage } from '../api/errorMessage.ts'
import { getVocabulary } from '../api/segments.ts'
import { formatNumber } from '../format.ts'
import type { Audience, Rule, Vocabulary } from '../segment/rule.ts'
import { addAlternative, countConditions, isValid, maxConditions, removeGroup, toForm, toRule } from '../segment/ruleForm.ts'
import { describeChange } from '../segment/describeChange.ts'
import { useAudiencePreview, type PreviewPhase } from '../segment/useAudiencePreview.ts'
import AudienceNumbers from './AudienceNumbers.vue'
import ConditionsEditor from './ConditionsEditor.vue'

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

const form = ref(toForm(props.rule))
const isFull = computed(() => countConditions(form.value) >= maxConditions)
const hasGroups = computed(() => form.value.groups.length > 0)
const vocabulary = ref<Vocabulary>()
const loadError = ref('')
const edited = computed(() => (isValid(form.value) ? toRule(form.value) : undefined))
const canApply = computed(() => !props.busy && vocabulary.value !== undefined && edited.value !== undefined)

const { phase, audience: preview } = useAudiencePreview(() => edited.value, props.language, props.audience)
const hint = computed(() => {
  if (hasGroups.value) {
    return form.value.conditions.length > 0 ? 'Herkes şu koşulların hepsine uymalı:' : 'Herkes için ortak koşul yok. İsterseniz ekleyin:'
  }
  return form.value.conditions.length > 0 ? 'Müşteriler şu koşulların hepsine uymalı:' : 'Koşul yokken bütün müşteriler seçilir.'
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
      <p class="lead">{{ hint }}</p>
      <ConditionsEditor v-model="form.conditions" :vocabulary="vocabulary" label="Herkes için" :full="isFull" />
      <p v-if="hasGroups" class="lead">{{ form.conditions.length > 0 ? 'Ayrıca şu gruplardan en az birine uymalı:' : 'Şu gruplardan en az birine uymalı:' }}</p>
      <template v-for="(group, index) in form.groups" :key="group.id">
        <p v-if="index > 0" class="or">veya</p>
        <fieldset class="group">
          <legend>{{ index + 1 }}. grup</legend>
          <ConditionsEditor v-model="group.conditions" :vocabulary="vocabulary" :label="`${index + 1}. grup`" :full="isFull" />
          <p v-if="group.conditions.length === 0" class="problem">Bu gruba en az bir koşul ekleyin veya grubu silin.</p>
          <button class="remove-group" type="button" @click="form = removeGroup(form, group.id)">{{ index + 1 }}. grubu sil</button>
        </fieldset>
      </template>
      <div v-if="!isFull">
        <button class="secondary" type="button" @click="form = addAlternative(form)">+ “Veya” grubu ekle</button>
        <p v-if="!hasGroups && form.conditions.length > 0" class="hint">Yukarıdaki koşullar 1. grup olur. Müşterinin iki gruptan birine uyması yeter.</p>
      </div>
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
