import assert from 'node:assert/strict'
import { test } from 'node:test'

import { errorMessage } from './errorMessage.ts'
import { ApiError } from './http.ts'

test('a known code gets its own message', () => {
  assert.match(errorMessage(new ApiError('invalid_brief')), /2\.000 karakter/)
})

test('anything else gets a general message without technical details', () => {
  for (const error of [new ApiError('new_code'), new TypeError('x is undefined')]) {
    assert.equal(errorMessage(error), 'Beklenmeyen bir hata oluştu. Yeniden deneyin.')
  }
})
