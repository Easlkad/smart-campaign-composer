import assert from 'node:assert/strict'
import { afterEach, mock, test } from 'node:test'
import { effectScope } from 'vue'

import { ApiError } from '../api/http.ts'
import { useSignIn } from './useSignIn.ts'

afterEach(() => mock.timers.reset())

function open(signIn: (username: string, password: string) => Promise<void>) {
  const scope = effectScope()
  const form = scope.run(() => useSignIn(signIn))!
  form.username.value = 'Ayse '
  form.password.value = 'secret'
  return { ...form, close: () => scope.stop() }
}

test('a wrong password is cleared and the name stays', async () => {
  const form = open(() => Promise.reject(new ApiError('wrong_credentials')))
  await form.submit()
  assert.equal(form.username.value, 'Ayse ')
  assert.equal(form.password.value, '')
  assert.match(form.error.value, /yanlış/)
  form.close()
})

test('the password stays when nobody has checked it', async () => {
  const form = open(() => Promise.reject(new ApiError('unreachable')))
  await form.submit()
  assert.equal(form.password.value, 'secret')
  assert.notEqual(form.error.value, '')
  form.close()
})

test('an empty form is not sent', async () => {
  const signIn = mock.fn(async () => {})
  const form = open(signIn)
  form.password.value = ''
  await form.submit()
  assert.equal(signIn.mock.callCount(), 0)
  assert.notEqual(form.error.value, '')
  form.close()
})

test('too many attempts pause this username until the time is over', async () => {
  mock.timers.enable({ apis: ['setInterval', 'Date'] })
  const signIn = mock.fn(() => Promise.reject(new ApiError('too_many_attempts', { retry_in_seconds: 90 })))
  const form = open(signIn)
  await form.submit()
  assert.equal(form.secondsToWait.value, 90)
  assert.equal(form.error.value, '')

  mock.timers.tick(30_000)
  assert.equal(form.secondsToWait.value, 60)
  await form.submit()
  assert.equal(signIn.mock.callCount(), 1)

  form.username.value = 'mehmet'
  assert.equal(form.secondsToWait.value, 0)
  form.username.value = ' AYSE'
  assert.equal(form.secondsToWait.value, 60)

  mock.timers.tick(60_000)
  assert.equal(form.secondsToWait.value, 0)
  form.close()
})
