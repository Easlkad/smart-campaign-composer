import assert from 'node:assert/strict'
import { test } from 'node:test'

import { assignTexts, nameLanguage, planLanguages } from './languages.ts'
import type { Audience } from './rule.ts'

const audience: Audience = {
  total: 111, sms: 60, email: 50,
  languages: [
    { language: 'en', text_language: 'en', total: 60, sms: 30, email: 20 },
    { language: 'tr', text_language: 'tr', total: 40, sms: 25, email: 25 },
    { language: 'de', text_language: 'tr', total: 6, sms: 5, email: 5 },
    { language: '', text_language: 'tr', total: 5, sms: 0, email: 0 },
  ],
}

function getsOf(available: string[], accepted: string[]) {
  return Object.fromEntries(assignTexts(audience, 'tr', available, accepted).map(({ language, gets }) => [language, gets]))
}

test('texts are planned only for languages that a recipient speaks', () => {
  assert.deepEqual(planLanguages(audience, 'tr'), ['tr', 'en'])
  assert.deepEqual(planLanguages({ ...audience, languages: audience.languages.slice(0, 1) }, 'tr'), ['en'])
  assert.deepEqual(planLanguages({ ...audience, languages: audience.languages.slice(3) }, 'tr'), [], 'nobody may be contacted')
})

test('everybody gets a text in their language or in the main one', () => {
  assert.deepEqual(getsOf(['tr', 'en'], []), { en: 'en', tr: 'tr', de: 'tr' })
})

test('a missing text is only replaced when that was accepted', () => {
  assert.deepEqual(getsOf(['tr'], []), { en: undefined, tr: 'tr', de: 'tr' })
  assert.deepEqual(getsOf(['tr'], ['en']), { en: 'tr', tr: 'tr', de: 'tr' })
  assert.deepEqual(getsOf(['en'], ['tr']), { en: 'en', tr: undefined, de: undefined })
})

test('languages have Turkish names', () => {
  assert.deepEqual(['tr', 'en', 'de', ''].map(nameLanguage), ['Türkçe', 'İngilizce', 'Almanca', 'Dili bilinmeyen'])
})
