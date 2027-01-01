<script setup lang="ts">
import { dismissals } from '../notices/dismissals.ts'

const { hidden, restoreHidden } = dismissals
</script>

<template>
  <p v-if="hidden.length > 0" class="hidden-notices">
    {{ hidden.length }} uyarı gizlendi.
    <button class="secondary" type="button" @click="restoreHidden">Göster</button>
  </p>
</template>

<style scoped src="./HiddenNotices.css"></style>
