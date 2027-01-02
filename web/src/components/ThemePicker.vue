<script setup lang="ts">
import { Monitor, Moon, Sun } from '@lucide/vue'
import type { Component } from 'vue'

import { createTheme, type Theme } from '../theme/theme.ts'

const options: { value: Theme; label: string; icon: Component }[] = [
  { value: 'system', label: 'Sistem', icon: Monitor },
  { value: 'light', label: 'Açık', icon: Sun },
  { value: 'dark', label: 'Koyu', icon: Moon },
]
const { theme, choose } = createTheme(() => window.localStorage, () => document.documentElement)
</script>

<template>
  <div class="themes" role="group" aria-label="Görünüm">
    <button
      v-for="{ value, label, icon } in options"
      :key="value"
      class="theme"
      type="button"
      :title="label"
      :aria-pressed="value === theme"
      @click="choose(value)"
    >
      <component :is="icon" class="icon" :size="18" aria-hidden="true" />
      <span class="label">{{ label }}</span>
    </button>
  </div>
</template>

<style scoped src="./ThemePicker.css"></style>
