import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'

import { getJSON, releaseRequests } from '../api/http.ts'
import { createSession } from './session.ts'

const ayse = { username: 'ayse', name: 'Ayşe', role: 'marketer', can_approve: false }
const mehmet = { username: 'mehmet', name: 'Mehmet', role: 'approver', can_approve: true }

/** What the page did besides its requests, in order. */
let events: string[] = []
let requests: string[] = []
let respond: () => Response

function answer(user: typeof ayse) {
  respond = () => Response.json({ user })
}

function refuse(status: number, code: string) {
  respond = () => Response.json({ code }, { status })
}

function open() {
  return createSession({
    forgetLastUser: () => events.push('forget'),
    reload: () => events.push('reload'),
    announce: (username) => events.push(`announce ${username}`),
  })
}

async function openAs(user: typeof ayse) {
  const session = open()
  answer(user)
  await session.load()
  return session
}

/** Any request of the page that finds the session gone. */
async function expire() {
  refuse(401, 'not_signed_in')
  await assert.rejects(getJSON('/campaigns'))
}

beforeEach(() => {
  events = []
  requests = []
  mock.method(globalThis, 'fetch', async (path: string, options?: RequestInit) => {
    requests.push(`${options?.method ?? 'GET'} ${path}`)
    return respond()
  })
})

afterEach(() => {
  releaseRequests()
  mock.restoreAll()
})

test('a page that is loaded with a session opens at once and forgets nothing', async () => {
  const session = await openAs(ayse)
  assert.equal(session.state.value, 'signed_in')
  assert.deepEqual(session.user.value, ayse)
  assert.deepEqual(events, [])
})

test('only the answer that nobody is signed in leads to the form', async () => {
  const session = open()
  refuse(401, 'not_signed_in')
  await session.load()
  assert.equal(session.state.value, 'signed_out')

  refuse(500, 'internal')
  await session.load()
  assert.equal(session.state.value, 'unreachable')
})

test('a new page does not know who was here before and forgets it', async () => {
  const session = open()
  refuse(401, 'not_signed_in')
  await session.load()

  refuse(401, 'wrong_credentials')
  await assert.rejects(session.signIn('ayse', 'x'))
  assert.equal(session.state.value, 'signed_out')
  assert.deepEqual(events, [])

  answer(ayse)
  await session.signIn('ayse', 'right')
  assert.equal(session.state.value, 'signed_in')
  assert.deepEqual(events, ['forget', 'announce ayse'])
})

test('after the end of the session nothing is sent until the same user is back', async () => {
  const session = await openAs(ayse)
  await expire()
  assert.equal(session.state.value, 'expired')
  requests = []
  await assert.rejects(getJSON('/info'))
  assert.deepEqual(requests, [])

  answer(ayse)
  await session.signIn('ayse', 'right')
  assert.equal(session.state.value, 'signed_in')
  assert.deepEqual(events, ['announce ayse'])
  assert.deepEqual(requests, ['POST /api/session'], 'nothing is repeated')
  await getJSON('/info')
})

test('another user gets a new page, and nothing of the old one is sent', async () => {
  const session = await openAs(ayse)
  await expire()
  answer(mehmet)
  await session.signIn('mehmet', 'right')
  assert.deepEqual(events, ['forget', 'announce mehmet', 'reload'])
  assert.equal(session.state.value, 'expired', 'the old page stays covered')
  await assert.rejects(getJSON('/info'))
})

test('a tab follows who signs in in another one', async () => {
  const session = await openAs(ayse)
  session.follow('ayse')
  assert.deepEqual(events, [])

  await expire()
  answer(ayse)
  session.follow('ayse')
  await new Promise(setImmediate)
  assert.equal(session.state.value, 'signed_in')

  session.follow('mehmet')
  assert.equal(session.state.value, 'expired')
  assert.deepEqual(events, ['reload'])
  await assert.rejects(getJSON('/info'))
})

test('coming back to a tab notices the end of the session and another user', async () => {
  const session = await openAs(ayse)
  respond = () => {
    throw new TypeError('offline')
  }
  await session.check()
  assert.equal(session.state.value, 'signed_in')

  refuse(401, 'not_signed_in')
  await session.check()
  assert.equal(session.state.value, 'expired')

  answer(mehmet)
  await session.check()
  assert.deepEqual(events, ['reload'])
})
