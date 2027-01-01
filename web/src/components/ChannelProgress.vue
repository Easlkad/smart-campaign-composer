<script setup lang="ts">
import { computed } from 'vue'

import { formatNumber } from '../format.ts'
import { describeReasons } from '../progress/describeReasons.ts'
import { countAll, countDone, type ChannelProgress } from '../progress/progress.ts'

const props = defineProps<{ name: string; channel: ChannelProgress }>()

const all = computed(() => countAll(props.channel))
const done = computed(() => countDone(props.channel))
const reasons = computed(() => describeReasons(props.channel.reasons))
const numbers = computed(() => [
  { label: 'Gönderildi', value: props.channel.sent },
  // Only shown for the few seconds in which there is something to prepare.
  ...(props.channel.preparing > 0 ? [{ label: 'Hazırlanıyor', value: props.channel.preparing }] : []),
  { label: 'Bekliyor', value: props.channel.waiting },
  { label: 'Atlandı', value: props.channel.skipped },
  { label: 'Başarısız', value: props.channel.failed },
  { label: 'Belirsiz', value: props.channel.unknown },
])
</script>

<template>
  <div class="channel">
    <div class="heading">
      <h3>{{ name }}</h3>
      <span>{{ formatNumber(done) }} / {{ formatNumber(all) }} tamamlandı</span>
    </div>
    <progress :value="done" :max="all || 1" :aria-label="`${name} gönderimi`" />

    <dl class="numbers">
      <div v-for="{ label, value } in numbers" :key="label">
        <dt>{{ label }}</dt>
        <dd>{{ formatNumber(value) }}</dd>
      </div>
    </dl>

    <ul v-if="reasons.length > 0" class="reasons">
      <li v-for="reason in reasons" :key="reason">{{ reason }}</li>
    </ul>
  </div>
</template>

<style scoped src="./ChannelProgress.css"></style>
