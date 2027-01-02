<script setup lang="ts">
import { nextTick, onMounted, ref, useTemplateRef } from 'vue'

import type { Restoring } from '../history/restore.ts'

const props = defineProps<{ version: number; restore: Restoring }>()
defineEmits<{ cancel: [] }>()

const phase = ref<'checking' | 'asking' | 'running' | 'done'>('checking')
const error = ref('')
const answer = ref('')
const box = useTemplateRef('box')

onMounted(async () => {
  box.value?.focus({ preventScroll: true })
  box.value?.scrollIntoView({ block: 'nearest' })
  error.value = await props.restore.prepare()
  phase.value = 'asking'
})

async function confirm() {
  if (phase.value !== 'asking' || props.restore.obstacle) return
  const knewRequest = props.restore.requested
  phase.value = 'running'
  // The question may have been open for a while.
  error.value = await props.restore.prepare()
  await nextTick()
  if (!error.value && props.restore.requested && !knewRequest) {
    error.value = 'Kampanya bu sırada onaya gönderildi. Geri getirirseniz bu talep düşer.'
  }
  const result = error.value ? undefined : await props.restore.run(props.version)
  if (result === undefined || result.error) {
    error.value ||= result?.error ?? ''
    phase.value = 'asking'
    await keepFocus()
    return
  }
  answer.value = result.changed
    ? `Sürüm ${props.version} geri getirildi ve yeni sürüm olarak kaydedildi.`
    : `Sürüm ${props.version} şu anki haliyle aynı, değişen bir şey olmadı.`
  phase.value = 'done'
  await keepFocus()
}

/** The pressed button goes away, or cannot hold the focus while the page is locked. */
async function keepFocus() {
  await nextTick()
  if (document.activeElement === document.body) box.value?.focus({ preventScroll: true })
}
</script>

<template>
  <div ref="box" class="notice question" :class="phase === 'done' ? 'notice-info' : 'notice-warning'" role="group" aria-label="Eski sürüme dönüş" tabindex="-1">
    <p v-if="phase === 'done'" role="status">{{ answer }}</p>
    <p v-else-if="phase === 'checking'" role="status">Kampanyanın güncel hali kontrol ediliyor…</p>
    <template v-else>
      <template v-if="!restore.outdated">
        <p>
          <strong>Sürüm {{ version }} geri getirilsin mi?</strong> Hedef kitle ve metinler o günkü haline döner. Şu anki hali, son
          değişiklikleriniz dahil, geçmişte kalır; ona da dönebilirsiniz.
        </p>
        <p v-if="restore.requested"><strong>Onay talebi düşer.</strong> Kampanyayı yeniden onaya göndermek gerekir.</p>
      </template>
      <p v-if="error || restore.obstacle" class="problem" role="alert">{{ error || restore.obstacle }}</p>
      <div class="buttons">
        <button v-if="restore.outdated" type="button" @click="restore.reload">Güncel halini aç</button>
        <button v-else type="button" :aria-disabled="phase === 'running' || restore.obstacle !== ''" @click="confirm">
          {{ phase === 'running' ? 'Geri getiriliyor…' : 'Geri getir' }}
        </button>
        <button class="secondary" type="button" :disabled="phase === 'running'" @click="$emit('cancel')">Vazgeç</button>
      </div>
    </template>
  </div>
</template>

<style scoped src="./RestoreQuestion.css"></style>
