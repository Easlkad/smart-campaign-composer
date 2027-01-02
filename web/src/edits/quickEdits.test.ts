import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { TextState } from '../content/textDraft.ts'
import { planTranslation } from './quickEdits.ts'

const states = (...texts: [language: string, variant: 'a' | 'b', phase: TextState['phase']][]) =>
  texts.map(([language, variant, phase]) => ({ language, variant, phase }) as TextState)

test('a translation asks for every text that is missing and has an original', () => {
  const all = states(['tr', 'a', 'editing'], ['tr', 'b', 'editing'], ['de', 'a', 'empty'], ['de', 'b', 'empty'])
  assert.deepEqual(planTranslation(all, 'de', 'tr'), { instruction: 'Türkçe metni Almanca diline çevir', scope: { languages: ['de'], variants: ['a', 'b'] } })
  const half = states(['tr', 'a', 'editing'], ['tr', 'b', 'empty'], ['de', 'a', 'empty'], ['de', 'b', 'empty'])
  assert.deepEqual(planTranslation(half, 'de', 'tr')?.scope?.variants, ['a'])
})

test('a finished text is never asked to be translated over', () => {
  const written = states(['tr', 'a', 'editing'], ['tr', 'b', 'editing'], ['de', 'a', 'editing'], ['de', 'b', 'empty'])
  assert.deepEqual(planTranslation(written, 'de', 'tr')?.scope?.variants, ['b'])
})

test('without an original there is nothing to translate', () => {
  assert.equal(planTranslation(states(['tr', 'a', 'empty'], ['de', 'a', 'empty']), 'de', 'tr'), undefined)
  assert.equal(planTranslation(states(['tr', 'a', 'empty']), 'tr', 'tr'), undefined)
})
