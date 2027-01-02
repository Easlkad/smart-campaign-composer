<script setup lang="ts">
import { computed } from 'vue'

import { formatNumber } from '../format.ts'
import { describeChannel } from '../progress/describeChannel.ts'
import type { ChannelProgress } from '../progress/progress.ts'

const props = defineProps<{ name: string; channel: ChannelProgress; stopped: boolean }>()

const description = computed(() => describeChannel(props.channel, props.stopped))
</script>

<template>
  <div class="channel">
    <div class="heading">
      <h3>{{ name }}</h3>
      <span>{{ description.summary }}</span>
    </div>
    <progress :value="description.reached" :max="description.all || 1" :aria-label="`${name} gönderimi`" />

    <dl class="numbers">
      <div v-for="{ label, value } in description.numbers" :key="label">
        <dt>{{ label }}</dt>
        <dd>{{ formatNumber(value) }}</dd>
      </div>
    </dl>

    <ul v-if="description.reasons.length > 0" class="reasons">
      <li v-for="reason in description.reasons" :key="reason">{{ reason }}</li>
    </ul>
  </div>
</template>

<style scoped src="./ChannelProgress.css"></style>
