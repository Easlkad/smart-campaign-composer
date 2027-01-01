<script setup lang="ts">
import { formatNumber } from '../format.ts'
import type { Audience } from '../segment/rule.ts'

defineProps<{
  audience: Audience
  /** The numbers belong to an older rule. */
  outdated?: boolean
}>()
</script>

<template>
  <dl class="audience" :class="{ outdated }">
    <div>
      <dt>Kişi</dt>
      <dd>{{ formatNumber(audience.total) }}</dd>
    </div>
    <div>
      <dt>SMS izni olan</dt>
      <dd>{{ formatNumber(audience.sms) }}</dd>
    </div>
    <div>
      <dt>Email izni olan</dt>
      <dd>{{ formatNumber(audience.email) }}</dd>
    </div>
  </dl>
</template>

<style scoped src="./AudienceNumbers.css"></style>
