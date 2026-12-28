import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeProblem } from './describeProblem.ts'

test('the value becomes part of the explanation', () => {
  assert.match(describeProblem({ path: 'sms', code: 'too_long', value: '12' }), /^12 karakter fazla/)
  assert.match(describeProblem({ path: 'sms', code: 'unknown_variable', value: 'link' }), /^\{\{link\}\}/)
})

test('an unknown code is still reported', () => {
  assert.equal(describeProblem({ path: 'sms', code: 'new_code' }), 'Bu metin gönderilemez.')
})
