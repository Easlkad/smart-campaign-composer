<script setup lang="ts">
import { nameAngle, type Angle, type Variant } from '../content/variants.ts'

export interface VariantRow {
  variant: Variant
  people: string
  sms: string
  email: string
}

defineProps<{ caption: string; angle: Angle; rows: VariantRow[] }>()
</script>

<template>
  <table class="recipients">
    <caption>{{ caption }}</caption>
    <thead>
      <tr>
        <th scope="col">Metin</th>
        <th scope="col" class="number">Kişi</th>
        <th scope="col" class="number">SMS</th>
        <th scope="col" class="number">Email</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="row in rows" :key="row.variant">
        <th scope="row">{{ row.variant === 'a' ? 'A (ilk metin)' : `B (${nameAngle(angle)})` }}</th>
        <td class="number">{{ row.people }}</td>
        <td class="number">{{ row.sms }}</td>
        <td class="number">{{ row.email }}</td>
      </tr>
    </tbody>
  </table>
  <p class="note">
    Bu sistem tıklama verisi toplamaz. Bu sayılar metinlerin kime ulaştığını gösterir, hangisinin daha iyi olduğunu göstermez; kazanan
    metin bunlara bakılarak seçilemez.
  </p>
</template>

<style scoped src="./RecipientTable.css"></style>
<style scoped src="./VariantTable.css"></style>
