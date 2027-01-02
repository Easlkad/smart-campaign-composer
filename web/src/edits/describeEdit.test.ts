import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeReason, describeScope, listRemarks, nameOutdated } from './describeEdit.ts'
import type { EditProposal } from './edits.ts'

const proposal = {
  draft: { rule: { conditions: [] }, languages: ['tr'], texts: [], angle_b: 'urgency' },
  checks: [{ language: 'tr', variant: 'b', draft: { problems: [{ path: 'sms', code: 'too_long', value: '12' }], warnings: [{ path: 'email_body', code: 'invented_discount', value: '40' }] } }],
  outdated: ['tr.b', 'en.a'],
} as unknown as EditProposal

test('a scope names only what it limits', () => {
  assert.equal(describeScope(null), '')
  assert.equal(describeScope({ languages: ['tr', 'de'], channels: ['sms'], variants: ['a'] }), 'Türkçe ve Almanca, SMS, A metni')
  assert.equal(describeScope({ channels: ['email'] }), 'email')
})

test('problems come before warnings and name their text', () => {
  const remarks = listRemarks(proposal)
  assert.deepEqual(remarks.map(({ serious }) => serious), [true, false])
  assert.match(remarks[0]!.text, /^Türkçe B, SMS: 12 karakter fazla/)
  assert.equal(nameOutdated(proposal), 'Türkçe B, İngilizce A')
})

test('a reason that this page does not know is still shown', () => {
  assert.equal(describeReason('something_new'), 'Bu kısım yapılamadı.')
})
