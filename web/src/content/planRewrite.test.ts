import assert from 'node:assert/strict'
import { test } from 'node:test'

import { planRewrite } from './planRewrite.ts'
import type { TextState } from './textDraft.ts'

function text(name: string, more: Partial<TextState> = {}): TextState {
  const [language, variant] = name.split('.')
  return { language, variant, phase: 'editing', edited: false, outdated: false, ...more } as TextState
}

function plan(...states: TextState[]) {
  const { texts, onlyNeeded } = planRewrite(states, ['tr', 'en'])
  return [texts.map(({ language, variant }) => `${language}.${variant}`).join(' '), onlyNeeded]
}

test('only what needs it is written again', () => {
  assert.deepEqual(plan(text('tr.a'), text('en.a')), ['tr.a en.a', false])
  assert.deepEqual(plan(text('tr.a'), text('en.a', { outdated: true })), ['en.a', true])
  assert.deepEqual(plan(text('tr.a'), text('en.a', { phase: 'empty' })), ['en.a', true])
})

test('a text that nobody would get is not written again', () => {
  assert.deepEqual(plan(text('tr.a'), text('de.a', { outdated: true })), ['tr.a', false])
  assert.deepEqual(plan(text('de.a'), text('de.b', { phase: 'empty' })), ['', false])
})

test('an edited text is never among them', () => {
  assert.deepEqual(plan(text('tr.a', { edited: true }), text('en.a')), ['en.a', false])
  assert.deepEqual(plan(text('tr.a', { edited: true, outdated: true }), text('en.a', { outdated: true })), ['en.a', true])
  assert.deepEqual(plan(text('tr.a', { edited: true, outdated: true })), ['', false])
})

test('text B follows text A, unless it was edited', () => {
  const outdated = text('tr.a', { outdated: true })
  assert.deepEqual(plan(outdated, text('en.a'), text('tr.b'), text('en.b')), ['tr.a tr.b', true])
  assert.deepEqual(plan(outdated, text('tr.b', { edited: true })), ['tr.a', true])
  assert.deepEqual(plan(text('tr.a', { edited: true }), text('tr.b', { outdated: true })), ['tr.b', true])
})
