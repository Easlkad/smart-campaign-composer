<script setup lang="ts">
import { Search, SlidersHorizontal } from '@lucide/vue'
import { computed, reactive, ref, useTemplateRef, watch } from 'vue'

import type { Person } from '../campaign/campaign.ts'
import { areReversed, maxTextLength, noFilters, type CampaignFilters } from '../campaign/filters.ts'
import StateFilter from './StateFilter.vue'

const props = defineProps<{
  filters: CampaignFilters
  /** What is being typed, which the filters get later. */
  text: string
  active: boolean
  creators: Person[]
  creatorsFailed: boolean
}>()
const emit = defineEmits<{ type: [text: string]; search: []; change: [changed: Partial<CampaignFilters>]; clear: [] }>()

const textInput = useTemplateRef('textInput')
/** Small screens have no room for the filters above the list. */
const open = ref(false)
const count = computed(() => {
  const { states, creator, createdFrom, createdTo, order } = props.filters
  return [states.length > 0, creator, createdFrom, createdTo, order !== noFilters.order].filter(Boolean).length
})

/** Stay on the screen while they are in the wrong order, and are not applied. */
const days = reactive({ createdFrom: '', createdTo: '' })
watch(
  () => props.filters,
  ({ createdFrom, createdTo }) => Object.assign(days, { createdFrom, createdTo }),
  { immediate: true },
)
const reversed = computed(() => areReversed(days.createdFrom, days.createdTo))

/** Whoever is in the address may be missing in the list, for example until it is loaded. */
const unlisted = computed(() => {
  const { creator } = props.filters
  return creator !== '' && !props.creators.some(({ username }) => username === creator) ? creator : undefined
})

function changeDay(field: keyof typeof days, event: Event) {
  const input = event.target as HTMLInputElement
  // While a year is typed, the browser also reports years like 0002.
  if (!input.validity.valid) return
  days[field] = input.value
  if (!reversed.value) {
    emit('change', { ...days })
  }
}

function clear() {
  emit('clear')
  textInput.value?.focus() // The button is gone.
}

function valueOf(event: Event): string {
  return (event.target as HTMLInputElement | HTMLSelectElement).value
}
</script>

<template>
  <form class="bar" role="search" aria-label="Kampanyalarda ara" @submit.prevent="emit('search')">
    <label class="text">
      <span class="label">Brief’te ara</span>
      <span class="field">
        <Search class="icon" :size="16" aria-hidden="true" />
        <input ref="textInput" type="search" :value="text" :maxlength="maxTextLength" autocomplete="off" enterkeyhint="search" @input="emit('type', valueOf($event))" />
      </span>
    </label>
    <button class="secondary opener" type="button" aria-controls="more-filters" :aria-expanded="open" @click="open = !open">
      <SlidersHorizontal :size="16" aria-hidden="true" />
      Filtreler{{ count > 0 ? ` (${count})` : '' }}
    </button>
    <div id="more-filters" class="more" :class="{ open }">
      <StateFilter :modelValue="filters.states" @update:modelValue="(states) => emit('change', { states })" />
      <label>
        <span class="label">Oluşturan</span>
        <select :value="filters.creator" @change="emit('change', { creator: valueOf($event) })">
          <option value="">Herkes</option>
          <option v-if="unlisted" :value="unlisted">{{ unlisted }}</option>
          <option v-for="creator in creators" :key="creator.username" :value="creator.username">{{ creator.name }}</option>
          <option v-if="creatorsFailed" disabled>Kişiler yüklenemedi</option>
        </select>
      </label>
      <label>
        <span class="label">Oluşturma, ilk gün</span>
        <input type="date" min="2020-01-01" max="9999-12-31" :value="days.createdFrom" :aria-invalid="reversed" aria-describedby="days-error" @change="changeDay('createdFrom', $event)" />
      </label>
      <label>
        <span class="label">Oluşturma, son gün</span>
        <input type="date" min="2020-01-01" max="9999-12-31" :value="days.createdTo" :aria-invalid="reversed" aria-describedby="days-error" @change="changeDay('createdTo', $event)" />
      </label>
      <label>
        <span class="label">Sıralama</span>
        <select :value="filters.order" @change="emit('change', { order: valueOf($event) as CampaignFilters['order'] })">
          <option value="newest">En yeni önce</option>
          <option value="oldest">En eski önce</option>
        </select>
      </label>
      <button v-if="active" class="secondary clear" type="button" @click="clear">Filtreleri temizle</button>
      <p id="days-error" class="error" role="alert">{{ reversed ? 'İlk gün, son günden sonra olamaz.' : '' }}</p>
    </div>
  </form>
</template>

<style scoped src="./CampaignFilterBar.css"></style>
