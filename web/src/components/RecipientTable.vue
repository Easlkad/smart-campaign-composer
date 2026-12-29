<script setup lang="ts">
import { formatNumber } from '../format.ts'
import { nameLanguage, type RecipientGroup } from '../segment/languages.ts'

defineProps<{ groups: RecipientGroup[] }>()
</script>

<template>
  <table class="recipients">
    <thead>
      <tr>
        <th scope="col">Müşterinin dili</th>
        <th scope="col">Alacağı metin</th>
        <th scope="col" class="number">SMS</th>
        <th scope="col" class="number">Email</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="group in groups" :key="group.language">
        <th scope="row">{{ nameLanguage(group.language) }}</th>
        <td v-if="group.gets === undefined" class="missing">Metin yok</td>
        <td v-else>
          {{ nameLanguage(group.gets) }}<template v-if="group.gets !== group.language"> (ana dil)</template>
        </td>
        <td class="number">{{ formatNumber(group.sms) }}</td>
        <td class="number">{{ formatNumber(group.email) }}</td>
      </tr>
    </tbody>
  </table>
</template>

<style scoped src="./RecipientTable.css"></style>
