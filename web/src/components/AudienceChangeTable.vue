<script setup lang="ts">
import type { AudienceChange, PeopleCount } from '../edits/edits.ts'
import { formatNumber } from '../format.ts'

defineProps<{ change: AudienceChange }>()

const rows: { name: string; key: keyof PeopleCount }[] = [
  { name: 'Kişi', key: 'total' },
  { name: 'SMS izinli', key: 'sms' },
  { name: 'Email izinli', key: 'email' },
]

const signed = (sign: string, count: number) => (count === 0 ? '0' : sign + formatNumber(count))
</script>

<template>
  <table>
    <thead>
      <tr>
        <td></td>
        <th scope="col">Şimdi</th>
        <th scope="col">Öneride</th>
        <th scope="col">Giren</th>
        <th scope="col">Çıkan</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="{ name, key } in rows" :key="key">
        <th scope="row">{{ name }}</th>
        <td>{{ formatNumber(change.before[key]) }}</td>
        <td class="new">{{ formatNumber(change.after[key]) }}</td>
        <td :class="{ joined: change.joined[key] > 0 }">{{ signed('+', change.joined[key]) }}</td>
        <td :class="{ left: change.left[key] > 0 }">{{ signed('−', change.left[key]) }}</td>
      </tr>
    </tbody>
  </table>
</template>

<style scoped src="./AudienceChangeTable.css"></style>
