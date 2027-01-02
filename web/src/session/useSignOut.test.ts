import assert from 'node:assert/strict'
import { mock, test } from 'node:test'

import { ApiError } from '../api/http.ts'
import { useSignOut } from './useSignOut.ts'

const screen = { mayLeave: () => true, finish: async () => true }

test('whoever wants to stay is not signed out', async () => {
  const signOut = mock.fn(async () => {})
  const { leave, error } = useSignOut(signOut, { ...screen, mayLeave: () => false })
  await leave()
  assert.equal(signOut.mock.callCount(), 0)
  assert.equal(error.value, '')
})

test('the last edit is saved first, and a failure keeps the session', async () => {
  let saved = false
  const signOut = mock.fn(async () => {})
  const { leave, error } = useSignOut(signOut, { ...screen, finish: async () => saved })
  await leave()
  assert.equal(signOut.mock.callCount(), 0)
  assert.match(error.value, /kaydedilemedi/)

  saved = true
  await leave()
  assert.equal(signOut.mock.callCount(), 1)
  assert.equal(error.value, '')
})

test('a session that the server could not end is not called ended', async () => {
  const { leave, error, busy } = useSignOut(() => Promise.reject(new ApiError('unreachable')), screen)
  await leave()
  assert.match(error.value, /hâlâ açık/)
  assert.equal(busy.value, false)
})
