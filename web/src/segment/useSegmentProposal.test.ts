import assert from 'node:assert/strict'
import { afterEach, mock, test } from 'node:test'

import { useSegmentProposal } from './useSegmentProposal.ts'
import type { Rule } from './rule.ts'

const everyone: Rule = { conditions: [] }
const ankara: Rule = { conditions: [{ type: 'city', cities: ['Ankara'] }] }

function answer(rule: Rule) {
  return Response.json({ language: 'tr', rule, unsupported: [], languages: ['tr', 'de'], audience: { total: 1, sms: 1, email: 1, languages: [{ language: 'de', text_language: 'de', available: true, total: 1, sms: 1, email: 1 }] } })
}

afterEach(() => mock.restoreAll())

test('an applied rule replaces the old one', async () => {
  mock.method(globalThis, 'fetch', async (path: string) => answer(path.endsWith('/edit') ? ankara : everyone))
  const segment = useSegmentProposal()
  await segment.compose('brief')
  segment.startEditing()

  assert.equal(await segment.applyRule(ankara), true)
  assert.deepEqual(segment.proposal.value?.rule, ankara)
  assert.equal(segment.editing.value, false)
})

test('a refused rule leaves the old one and the editor open', async () => {
  mock.method(globalThis, 'fetch', async (path: string) =>
    path.endsWith('/edit') ? Response.json({ code: 'invalid_rule' }, { status: 422 }) : answer(everyone))
  const segment = useSegmentProposal()
  await segment.compose('brief')
  segment.startEditing()

  assert.equal(await segment.applyRule(ankara), false)
  assert.deepEqual(segment.proposal.value?.rule, everyone)
  assert.equal(segment.editing.value, true)
  assert.match(segment.editError.value, /kuralında hata/)
})

test('an edit of an abandoned brief is ignored', async () => {
  mock.method(globalThis, 'fetch', async (path: string) => answer(path.endsWith('/edit') ? ankara : everyone))
  const segment = useSegmentProposal()
  await segment.compose('brief')

  const applying = segment.applyRule(ankara)
  segment.clear()
  assert.equal(await applying, false)
  assert.equal(segment.proposal.value, undefined)
})

test('an edited rule does not change the chosen languages', async () => {
  mock.method(globalThis, 'fetch', async (path: string) => answer(path.endsWith('/edit') ? ankara : everyone))
  const segment = useSegmentProposal()
  await segment.compose('brief')
  segment.chooseLanguages(['tr'])
  assert.equal(segment.proposal.value?.audience.languages[0]?.text_language, 'tr')

  await segment.applyRule(ankara)
  assert.deepEqual(segment.proposal.value?.languages, ['tr'])
  assert.equal(segment.proposal.value?.audience.languages[0]?.text_language, 'tr', 'the api does not know the choice')
})
