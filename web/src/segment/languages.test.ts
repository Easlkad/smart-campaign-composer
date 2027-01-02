import assert from 'node:assert/strict'
import { test } from 'node:test'

import { assignLanguages, assignTexts, findMissingVariants, findNewLanguages, nameLanguage, planLanguages } from './languages.ts'
import type { Audience } from './rule.ts'

const audience: Audience = {
  total: 111, sms: 60, email: 50,
  languages: [
    { language: 'en', text_language: 'en', available: true, total: 60, sms: 30, email: 20 },
    { language: 'tr', text_language: 'tr', available: true, total: 40, sms: 25, email: 25 },
    { language: 'de', text_language: 'tr', available: true, total: 6, sms: 5, email: 5 },
    { language: '', text_language: 'tr', available: false, total: 5, sms: 0, email: 0 },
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

test('text B is only missing where somebody would get it', () => {
  const only = (language: string) => ({ ...audience, languages: audience.languages.filter((group) => group.language === language) })
  assert.deepEqual(findMissingVariants(audience, 'tr', ['tr', 'en', 'fr'], ['tr']), ['en'], 'nobody speaks French')
  assert.deepEqual(findMissingVariants(only('en'), 'tr', ['tr', 'en'], ['en']), [], 'nobody gets the main text')
  assert.deepEqual(findMissingVariants(only('de'), 'tr', ['tr', 'en'], ['en']), ['tr'], 'there is no German text')
  assert.deepEqual(findMissingVariants(only(''), 'tr', ['tr'], []), [], 'nobody may be contacted')
})

test('languages have Turkish names', () => {
  assert.deepEqual(['tr', 'en', 'de', ''].map(nameLanguage), ['Türkçe', 'İngilizce', 'Almanca', 'Dili bilinmeyen'])
})

test('whoever speaks a language that is not chosen gets the main text', () => {
  const gets = (chosen: string[]) => assignLanguages(audience, chosen, 'tr').languages.map((group) => group.text_language)
  assert.deepEqual(gets(['tr', 'de']), ['tr', 'tr', 'de', 'tr'])
  assert.deepEqual(planLanguages(assignLanguages(audience, ['tr', 'de'], 'tr'), 'tr'), ['tr', 'de'])
})

test('only a language that came into the audience is asked about', () => {
  const before = { ...audience, languages: audience.languages.slice(0, 2) }
  const found = (chosen: string[], after = audience) => findNewLanguages(before, after, chosen).map((group) => group.language)
  assert.deepEqual(found(['tr']), ['de'], 'English was left out before, and nobody can choose the unknown one')
  assert.deepEqual(found(['tr', 'de']), [])
  assert.deepEqual(found(['tr'], { ...audience, languages: audience.languages.map((group) => ({ ...group, available: false })) }), [])
})
