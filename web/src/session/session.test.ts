import assert from 'node:assert/strict'
import { afterEach, mock, test } from 'node:test'

import { createSession } from './session.ts'

afterEach(() => mock.restoreAll())

const user = { username: 'ayse', name: 'Ayşe', role: 'marketer', can_approve: false }

function answer(response: () => Response) {
  mock.method(globalThis, 'fetch', async () => response())
}

function refuse(status: number, code: string) {
  answer(() => Response.json({ code }, { status }))
}

test('a page that is loaded with a session opens at once and forgets nothing', async () => {
  const forget = mock.fn()
  const session = createSession(forget)
  assert.equal(session.state.value, 'loading')

  answer(() => Response.json({ user }))
  await session.load()
  assert.equal(session.state.value, 'signed_in')
  assert.deepEqual(session.user.value, user)
  assert.equal(forget.mock.callCount(), 0)
})

test('only the answer that nobody is signed in leads to the form', async () => {
  const session = createSession(() => {})
  refuse(401, 'not_signed_in')
  await session.load()
  assert.equal(session.state.value, 'signed_out')

  refuse(500, 'internal')
  await session.load()
  assert.equal(session.state.value, 'unreachable')
})

test('signing in forgets the last user before the application is shown', async () => {
  const states: string[] = []
  const session = createSession(() => states.push(session.state.value))
  refuse(401, 'not_signed_in')
  await session.load()

  refuse(401, 'wrong_credentials')
  await assert.rejects(session.signIn('ayse', 'x'))
  assert.equal(session.state.value, 'signed_out')
  assert.deepEqual(states, [])

  answer(() => Response.json({ user }))
  await session.signIn('ayse', 'right')
  assert.deepEqual(states, ['signed_out'])
  assert.equal(session.state.value, 'signed_in')
})
