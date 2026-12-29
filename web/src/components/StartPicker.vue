<script setup lang="ts">
import { latestStart, suggestStart, toTurkeyClock } from '../campaign/schedule.ts'

/** The start as a Turkish clock shows it, or undefined for right now. */
const start = defineModel<string | undefined>({ required: true })

const earliest = toTurkeyClock(Date.now())
const latest = toTurkeyClock(latestStart(Date.now()))
</script>

<template>
  <fieldset class="picker">
    <legend>Ne zaman gönderilsin?</legend>
    <label>
      <input type="radio" name="start" :checked="start === undefined" @change="start = undefined" />
      Onaydan hemen sonra
    </label>
    <label>
      <input type="radio" name="start" :checked="start !== undefined" @change="start = suggestStart(Date.now())" />
      İleri bir saatte
    </label>
    <template v-if="start !== undefined">
      <label class="time">
        Başlama saati (Türkiye saati)
        <input v-model="start" type="datetime-local" :min="earliest" :max="latest" />
      </label>
      <ul class="notes">
        <li>Bu, gönderimin başlama saatidir. Kuyrukta başka kampanya varsa gecikebilir.</li>
        <li>Alıcılar onayda belirlenir, sonradan kitleye girenler eklenmez. “Son 30 gün” gibi süreler onay anından geriye sayılır.</li>
        <li>Onaydan sonra saat değiştirilemez, yalnızca kampanya iptal edilebilir.</li>
      </ul>
    </template>
  </fieldset>
</template>

<style scoped src="./StartPicker.css"></style>
