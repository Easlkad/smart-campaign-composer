import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Draft } from '../campaign/campaign.ts'
import type { Text } from '../content/content.ts'
import type { Variant } from '../content/variants.ts'
import { compareRevisions, describeRevision } from './compareRevisions.ts'

function text(language: string, variant: Variant, sms: string): Text {
  return { language, variant, sms, email_subject: 'Konu', email_body: 'Metin', written_for: null, edited: false, recheck: false }
}

const before: Draft = { rule: { conditions: [{ type: 'city', cities: ['İstanbul'] }] }, languages: ['tr'], texts: [text('tr', 'a', 'Hemen gel')], angle_b: '' }

function names(after: Draft, from = before): string[] {
  return compareRevisions(from, after).differences.map(({ name, kind }) => `${name}: ${kind}`)
}

test('only the parts that are different are listed', () => {
  const after: Draft = { ...before, rule: { conditions: [{ type: 'city', cities: ['İstanbul', 'Ankara'] }] }, texts: [text('tr', 'a', 'Bugün gel')] }
  const { differences, unchanged } = compareRevisions(before, after)
  assert.deepEqual(names(after), ['Hedef kitle: changed', 'Türkçe, SMS: changed'])
  assert.deepEqual(unchanged, ['Mesaj dilleri', 'Türkçe, Email konusu', 'Türkçe, Email metni'])
  assert.deepEqual(differences[1]?.after, [{ text: 'Bugün', changed: true }, { text: ' gel', changed: false }])
})

test('a language is added or removed', () => {
  const both: Draft = { ...before, texts: [...before.texts, text('en', 'a', 'Come')] }
  assert.deepEqual(names(both), ['İngilizce, SMS: added', 'İngilizce, Email konusu: added', 'İngilizce, Email metni: added'])
  assert.deepEqual(names(before, both), ['İngilizce, SMS: removed', 'İngilizce, Email konusu: removed', 'İngilizce, Email metni: removed'])
})

test('an A/B test begins', () => {
  const after: Draft = { ...before, angle_b: 'urgency', texts: [...before.texts, text('tr', 'b', 'Kaçırma')] }
  assert.deepEqual(names(after), ['B metninin yaklaşımı: added', 'Türkçe B, SMS: added', 'Türkçe B, Email konusu: added', 'Türkçe B, Email metni: added'])
})

test('nothing that a person sees is different', () => {
  const decomposed = { ...before, texts: [{ ...text('tr', 'a', 'Hemen gel'), email_subject: 'Konu', edited: true }] }
  assert.deepEqual(names(decomposed), [])
  const spelled = (sms: string): Draft => ({ ...before, texts: [text('tr', 'a', sms)] })
  assert.deepEqual(names(spelled('ş'.normalize('NFD')), spelled('ş')), [])
})

test('a single version is described with the same words', () => {
  assert.deepEqual(describeRevision(before), [
    { name: 'Hedef kitle', text: 'Şehir: İstanbul' },
    { name: 'Mesaj dilleri', text: 'Türkçe' },
    { name: 'Türkçe, SMS', text: 'Hemen gel' },
    { name: 'Türkçe, Email konusu', text: 'Konu' },
    { name: 'Türkçe, Email metni', text: 'Metin' },
  ])
})

test('the same words for other texts are another instruction', () => {
  const limited: Draft = { ...before, instructions: [{ text: 'kısalt', scope: { languages: ['tr'], channels: ['sms'] } }] }
  assert.deepEqual(names(limited), ['Sonraki yazımlar için talimatlar: added'])
  assert.deepEqual(names({ ...before, instructions: [{ text: 'kısalt', scope: null }] }, limited), ['Sonraki yazımlar için talimatlar: changed'])
  assert.deepEqual(names({ ...before, instructions: [] }, limited), ['Sonraki yazımlar için talimatlar: removed'])
})

test('another choice of languages is a difference of its own', () => {
  assert.deepEqual(names({ ...before, languages: ['tr', 'de'] }), ['Mesaj dilleri: changed'])
  assert.deepEqual(names({ ...before, languages: ['tr', 'de', 'en'] }, { ...before, languages: ['tr', 'en', 'de'] }), [], 'only the order is different')
})
