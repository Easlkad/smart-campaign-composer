import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeReason, describeScope, describeSmsSizes, listRemarks, nameOutdated } from './describeEdit.ts'
import type { EditProposal } from './edits.ts'

const proposal = {
  draft: { rule: { conditions: [] }, languages: ['tr'], texts: [], angle_b: 'urgency' },
  checks: [{ language: 'tr', variant: 'b', draft: { problems: [{ path: 'sms', code: 'too_long', value: '12' }], warnings: [{ path: 'email_body', code: 'invented_discount', value: '40' }] } }],
  outdated: ['tr.b', 'en.a'],
} as unknown as EditProposal

test('a scope names only what it limits', () => {
  assert.equal(describeScope(null, true), '')
  assert.equal(describeScope({ languages: ['tr', 'de'], channels: ['sms'], variants: ['a'] }, true), 'Türkçe ve Almanca, A metni, SMS')
  assert.equal(describeScope({ languages: ['tr'], channels: ['email'], variants: ['a'] }, false), 'Türkçe, email', 'there is only one text')
})

test('problems come before warnings and name their text', () => {
  const remarks = listRemarks(proposal)
  assert.deepEqual(remarks.map(({ serious }) => serious), [true, false])
  assert.match(remarks[0]!.text, /^Türkçe B, SMS: 12 karakter fazla/)
  assert.equal(nameOutdated(proposal), 'Türkçe B, İngilizce A')
})

test('the size of a new SMS is told with its parts', () => {
  const review = { sizes: { sms: { length: 1078, limit: 160 } }, sms_size: { encoding: 'UCS-2', parts: 2 } }
  const sized = (scope: EditProposal['scope'], ...languages: string[]) => describeSmsSizes({ ...proposal, scope, checks: languages.map((language) => ({ language, variant: 'a', draft: review })) } as unknown as EditProposal).map(({ text }) => text)
  assert.deepEqual(sized({ channels: ['sms'] }, 'tr'), ['SMS: en fazla 1.078 / 160 karakter, örnek müşterilerde kişi başına 2 SMS'])
  assert.match(sized(null, 'tr', 'en')[1]!, /^İngilizce A, SMS: /)
  assert.deepEqual(sized({ channels: ['email'] }, 'tr'), [])
})

test('a reason that this page does not know is still shown', () => {
  assert.notEqual(describeReason('no_change'), describeReason('something_new'))
  assert.notEqual(describeReason('not_understood'), describeReason('something_new'))
  assert.equal(describeReason('something_new'), 'Bu kısım yapılamadı.')
})
