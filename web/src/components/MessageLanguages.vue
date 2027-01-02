<script setup lang="ts">
import { computed, nextTick, useTemplateRef } from 'vue'

import type { SegmentProposal } from '../api/segments.ts'
import { formatNumber } from '../format.ts'
import { nameLanguage } from '../segment/languages.ts'
import type { LanguageAudience } from '../segment/rule.ts'

const props = defineProps<{
  proposal: SegmentProposal
  /** All languages that a campaign can be written in, once they are known. */
  offered?: string[]
  /** The languages that have a text already. */
  written: string[]
  /** How many texts the campaign needs, each of which costs a call to the model. */
  textCount: number
  /** Languages that came into the audience with the last edit of the rule. */
  arrived: LanguageAudience[]
  disabled: boolean
  locked: boolean
  /** The campaign waits for an approval, which another choice would take back. */
  requested: boolean
}>()
const emit = defineEmits<{ choose: [languages: string[]]; dismiss: [] }>()

const title = useTemplateRef('title')

const list = new Intl.ListFormat('tr')

const main = computed(() => props.proposal.language)
const mainName = computed(() => nameLanguage(main.value))
const isChosen = (language: string) => props.proposal.languages.includes(language)
const countPeople = (language: string) => props.proposal.audience.languages.find((group) => group.language === language)?.total ?? 0

/** What somebody in the audience speaks, and what would be left behind without them. */
const rows = computed(() => {
  const groups = props.proposal.audience.languages
  const spoken = groups.filter((group) => group.total > 0 && (group.available || isChosen(group.language))).map((group) => group.language)
  const others = [...new Set([...spoken, ...props.written])].filter((language) => language !== main.value)
  return [main.value, ...others.sort((a, b) => countPeople(b) - countPeople(a))]
})
const unspoken = computed(() => (props.offered ?? []).filter((language) => !rows.value.includes(language)))
const otherPeople = computed(() =>
  props.proposal.audience.languages.filter((group) => !rows.value.includes(group.language)).reduce((sum, group) => sum + group.total, 0),
)
const arrivedNames = computed(() => list.format(props.arrived.map((group) => nameLanguage(group.language))))
const arrivedPeople = computed(() => props.arrived.reduce((sum, group) => sum + group.total, 0))

async function toggle(language: string, box: HTMLInputElement) {
  const { languages } = props.proposal
  emit('choose', isChosen(language) ? languages.filter((other) => other !== language) : [...languages, language])
  await nextTick()
  box.checked = isChosen(language) // The browser has changed the box, even if the marketer then said no.
}

function addArrived() {
  leaveQuestion()
  emit('choose', [...props.proposal.languages, ...props.arrived.map((group) => group.language)])
}

function dismissArrived() {
  leaveQuestion()
  emit('dismiss')
}

/** The button goes away with the question, and the keyboard would start again at the top of the page. */
function leaveQuestion() {
  title.value?.focus({ preventScroll: true })
}
</script>

<template>
  <section class="languages" aria-labelledby="languages-title">
    <h2 id="languages-title" ref="title" tabindex="-1">Mesaj dilleri</h2>
    <p class="note">Seçilmeyen dilleri konuşanlar mesajı {{ mainName }} alır. Ana dil, brief’in dilidir.</p>
    <p v-if="requested && !locked" class="notice notice-warning">Onay bekliyor. Dilleri değiştirirseniz onay talebi düşer.</p>

    <div v-if="arrived.length > 0 && !locked" class="notice notice-warning arrived" role="status">
      <p>
        <strong>Kitleye {{ arrivedNames }} konuşan {{ formatNumber(arrivedPeople) }} kişi girdi.</strong>
        Seçili değil, bu kişiler {{ mainName }} mesaj alacak.
      </p>
      <div class="buttons">
        <button type="button" :disabled="disabled" @click="addArrived">{{ arrivedNames }} ekle</button>
        <button class="secondary" type="button" @click="dismissArrived">{{ mainName }} alsınlar</button>
      </div>
    </div>

    <ul>
      <li v-for="language in rows" :key="language">
        <label>
          <input type="checkbox" :checked="isChosen(language)" :disabled="disabled || locked || language === main" @change="toggle(language, $event.target as HTMLInputElement)" />
          <span>{{ nameLanguage(language) }} <span v-if="language === main" class="main">ana dil</span></span>
        </label>
        <span class="people">{{ formatNumber(countPeople(language)) }} kişi</span>
        <span class="gets">{{ isChosen(language) ? '' : `${mainName} alacak` }}</span>
      </li>
    </ul>

    <p v-if="otherPeople > 0" class="note">Dili bilinmeyen veya seçilemeyen {{ formatNumber(otherPeople) }} kişi {{ mainName }} alacak.</p>
    <p v-if="unspoken.length > 0 && !locked" class="note">Bu kitlede konuşanı olmayan diller: {{ unspoken.map(nameLanguage).join(', ') }}.</p>
    <p v-if="!locked" class="note">Bütün metinleri yazmak {{ textCount }} Claude çağrısı yapar.</p>
  </section>
</template>

<style scoped src="./MessageLanguages.css"></style>
