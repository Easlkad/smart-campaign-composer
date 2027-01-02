import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'

import { getJSON, releaseRequests } from '../api/http.ts'
import { createSession } from './session.ts'
import type { User } from './user.ts'

const ayse = { username: 'ayse', name: 'Ayşe', role: 'marketer', can_approve: false }
const mehmet = { username: 'mehmet', name: 'Mehmet', role: 'approver', can_approve: true }

/** What the page did besides its requests, in order. */
let events: string[] = []
let requests: string[] = []
let respond: () => Response

const hour = 3_600_000

function answer(user: typeof ayse, left = hour) {
  respond = () => Response.json({ user, expires_at: new Date(Date.now() + left).toISOString() })
}

function refuse(status: number, code: string) {
  respond = () => Response.json({ code }, { status })
}

function open() {
  return createSession({
    forgetLastUser: () => events.push('forget'),
    reload: () => events.push('reload'),
    announce: (current) => events.push(`announce ${current?.user.username ?? 'nobody'}`),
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
  mock.timers.enable({ apis: ['setTimeout', 'Date'] })
  events = []
  requests = []
  mock.method(globalThis, 'fetch', async (path: string, options?: RequestInit) => {
    requests.push(`${options?.method ?? 'GET'} ${path}`)
    return respond()
  })
})

afterEach(() => {
  releaseRequests()
  mock.timers.reset()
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
  await expire()
  requests = []
  session.follow({ user: ayse as User, endsAt: Date.now() + hour })
  assert.equal(session.state.value, 'signed_in')
  assert.deepEqual(requests, [], 'the other tab has already asked')

  session.follow({ user: mehmet as User, endsAt: Date.now() + hour })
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

test('the page is covered when the session ends', async () => {
  const session = await openAs(ayse)
  requests = []
  mock.timers.tick(hour - 1)
  assert.deepEqual(requests, [], 'nothing is asked before the end')

  refuse(401, 'not_signed_in')
  mock.timers.tick(1)
  await new Promise(setImmediate)
  assert.equal(session.state.value, 'expired')
  assert.deepEqual(requests, ['GET /api/session'])
  mock.timers.tick(hour)
  assert.equal(requests.length, 1)
})

test('a session that was used in the meantime goes on until its new end', async () => {
  const session = await openAs(ayse)
  answer(ayse, hour / 2)
  mock.timers.tick(hour)
  await new Promise(setImmediate)
  assert.equal(session.state.value, 'signed_in')

  respond = () => {
    throw new TypeError('offline')
  }
  mock.timers.tick(hour / 2)
  await new Promise(setImmediate)
  assert.equal(session.state.value, 'expired', 'nobody knows, so nothing is shown')
})

test('a wrong clock of this computer changes nothing', async () => {
  const session = open()
  respond = () => new Response(JSON.stringify({ user: ayse, expires_at: '2030-01-01T10:10:00Z' }), { headers: { date: 'Tue, 01 Jan 2030 10:00:00 GMT' } })
  await session.load()
  refuse(401, 'not_signed_in')
  mock.timers.tick(599_000)
  await new Promise(setImmediate)
  assert.equal(session.state.value, 'signed_in')
  mock.timers.tick(1000)
  await new Promise(setImmediate)
  assert.equal(session.state.value, 'expired')
})

test('signing out leaves nothing behind, and the other tabs are covered', async () => {
  const session = await openAs(ayse)
  refuse(502, 'internal')
  await assert.rejects(session.signOut())
  assert.equal(session.state.value, 'signed_in')
  assert.deepEqual(events, [])

  respond = () => new Response(null, { status: 204 })
  await session.signOut()
  assert.deepEqual(events, ['forget', 'announce nobody', 'reload'])
  await assert.rejects(getJSON('/info'))

  const other = await openAs(ayse)
  other.follow(null)
  assert.equal(other.state.value, 'expired')
})

test('a refused request makes the page ask again what the user may do', async () => {
  const session = await openAs(mehmet)
  mock.method(globalThis, 'fetch', async (path: string) =>
    path === '/api/session'
      ? Response.json({ user: { ...mehmet, can_approve: false }, expires_at: new Date(Date.now() + hour).toISOString() })
      : Response.json({ code: 'not_allowed' }, { status: 403 }),
  )
  await assert.rejects(getJSON('/campaigns/7/approve'))
  await new Promise(setImmediate)
  assert.equal(session.user.value?.can_approve, false)
  assert.equal(session.state.value, 'signed_in')
})
