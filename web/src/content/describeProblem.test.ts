import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeProblem, describeWarning } from './describeProblem.ts'

test('the value becomes part of the explanation', () => {
  assert.match(describeProblem({ path: 'sms', code: 'too_long', value: '12' }), /^12 karakter fazla/)
  assert.match(describeProblem({ path: 'sms', code: 'unknown_variable', value: 'link' }), /^\{\{link\}\}/)
  for (const code of ['untrusted_link', 'insecure_link', 'link_variable', 'invented_link']) {
    assert.match(describeProblem({ path: 'sms', code, value: 'sahte.example' }), /“sahte\.example”/)
  }
})

test('an unknown code is still reported', () => {
  assert.equal(describeProblem({ path: 'sms', code: 'new_code' }), 'Bu metin gönderilemez.')
  assert.equal(describeWarning({ path: 'email_subject', code: 'new_code' }), 'Göndermeden önce bu alanı gözden geçirin.')
  assert.match(describeWarning({ path: 'email_subject', code: 'similar_to_a', value: '60' }), /^Konu A’nınkine çok benziyor \(ortak kelimeler: %60\)/)
  assert.match(describeWarning({ path: 'sms', code: 'invented_discount', value: '40' }), /%40/)
})
