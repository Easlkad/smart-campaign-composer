<script setup lang="ts">
import { createTheme, type Theme } from '../theme/theme.ts'

const options: { value: Theme; label: string }[] = [
  { value: 'system', label: 'Sistem' },
  { value: 'light', label: 'Açık' },
  { value: 'dark', label: 'Koyu' },
]
const { theme, choose } = createTheme(() => window.localStorage, () => document.documentElement)
</script>

<template>
  <div class="themes" role="group" aria-label="Görünüm">
    <button
      v-for="{ value, label } in options"
      :key="value"
      class="theme"
      type="button"
      :aria-pressed="value === theme"
      @click="choose(value)"
    >
      {{ label }}
    </button>
  </div>
</template>

<style scoped src="./ThemePicker.css"></style>
