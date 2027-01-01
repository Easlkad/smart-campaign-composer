<script setup lang="ts">
import { computed, ref } from 'vue'

import { angles, type Angle } from '../content/variants.ts'

/** Offers an A/B test. It stays closed, because most campaigns need none. */
defineProps<{ disabled: boolean; languageCount: number }>()
defineEmits<{ add: [angle: Angle] }>()

const chosen = ref<Angle>('benefit')
const description = computed(() => angles.find(({ value }) => value === chosen.value)!)
</script>

<template>
  <details class="picker">
    <summary>A/B testi ekle (isteğe bağlı)</summary>
    <p>
      İkinci bir metin yazılır ve müşterilerin yaklaşık yarısı onu alır. B metninin, şimdiki metinden hangi açıyla ayrılacağını seçin.
      Açı bütün dillerde aynıdır.
    </p>
    <fieldset>
      <legend>B metninin açısı</legend>
      <label v-for="{ value, name } in angles" :key="value">
        <input v-model="chosen" type="radio" name="angle" :value="value" />
        {{ name }}
      </label>
    </fieldset>
    <p class="hint">{{ description.explanation }} Örnek: “{{ description.example }}”</p>
    <button class="secondary" type="button" :disabled="disabled" @click="$emit('add', chosen)">
      B metnini yaz{{ languageCount > 1 ? ` (${languageCount} dilde)` : '' }}
    </button>
  </details>
</template>

<style scoped src="./VariantPicker.css"></style>
