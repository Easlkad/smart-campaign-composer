import assert from 'node:assert/strict'
import { test } from 'node:test'

import { errorMessage } from './errorMessage.ts'
import { ApiError } from './http.ts'

test('a known code gets its own message', () => {
  assert.match(errorMessage(new ApiError('invalid_brief')), /2\.000 karakter/)
})

test('a refusal tells the reason', () => {
  assert.match(errorMessage(new ApiError('brief_refused', ['fraud'])), /başka bir kurum/)
  assert.match(errorMessage(new ApiError('brief_refused', ['other'])), /işlemeyi reddetti/)
  assert.match(errorMessage(new ApiError('brief_refused')), /işlemeyi reddetti/)
})

test('personal data is named by its kind', () => {
  assert.match(errorMessage(new ApiError('personal_data', ['phone_number', 'national_id'])), /cep telefonu numarası, TC kimlik numarası/)
  assert.match(errorMessage(new ApiError('personal_data_in_text', ['card_number'])), /^A metninde/)
})

test('anything else gets a general message without technical details', () => {
  for (const error of [new ApiError('new_code'), new TypeError('x is undefined')]) {
    assert.equal(errorMessage(error), 'Beklenmeyen bir hata oluştu. Yeniden deneyin.')
  }
})
