<script setup lang="ts">
import type { Difference } from '../history/compareRevisions.ts'

defineProps<{ differences: Difference[] }>()

const kinds: Record<Difference['kind'], string> = { changed: 'Değişti', added: 'Eklendi', removed: 'Kaldırıldı' }
</script>

<template>
  <section v-for="{ name, kind, before: old, after: now } in differences" :key="name" class="difference before-after">
    <h3>
      {{ name }} <span class="kind">{{ kinds[kind] }}</span>
    </h3>
    <div class="side">
      <p class="label">Önce</p>
      <p v-if="kind === 'added'" class="missing">Yoktu</p>
      <p v-else class="text"><component :is="changed ? 'del' : 'span'" v-for="({ text, changed }, index) in old" :key="index">{{ text }}</component></p>
    </div>
    <div class="side">
      <p class="label">Sonra</p>
      <p v-if="kind === 'removed'" class="missing">Kaldırıldı</p>
      <p v-else class="text"><component :is="changed ? 'ins' : 'span'" v-for="({ text, changed }, index) in now" :key="index">{{ text }}</component></p>
    </div>
  </section>
</template>

<style scoped src="./DifferenceList.css"></style>
