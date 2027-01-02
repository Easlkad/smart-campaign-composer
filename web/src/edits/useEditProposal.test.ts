import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope, type EffectScope } from 'vue'

import type { Campaign } from '../campaign/campaign.ts'
import type { EditRequest } from './edits.ts'
import { useEditProposal } from './useEditProposal.ts'

const campaign = { id: '7', version: 3 } as Campaign
const request: EditRequest = { instruction: 'kısalt', scope: { languages: ['tr'] } }
const find = async () => campaign

const plan = (alternatives = 1) => ({ alternatives, texts: [], unfulfilled: [] })
const progress = (text: string, alternative = 1) => ({ alternative, language: 'tr', variant: 'a', field: 'sms', text, length: 1, limit: 160 })
const proposal = (alternative = 1) => ({ proposal_id: `p${alternative}`, alternative })

let scope: EffectScope
let sent: unknown[]
let answer: () => Response | Promise<Response>

function stream(...events: [name: string, data: unknown][]) {
  return new Response(events.map(([name, data]) => `event: ${name}\ndata: ${JSON.stringify(data)}\n\n`).join(''))
}

function newEdit() {
  return scope.run(() => useEditProposal())!
}

beforeEach(() => {
  scope = effectScope()
  sent = []
  mock.method(globalThis, 'fetch', async (path: string, options: RequestInit) => {
    sent.push([path, JSON.parse(options.body as string)])
    return answer()
  })
})

afterEach(() => {
  scope.stop()
  mock.restoreAll()
})

test('a proposal is asked for the version on the screen', async () => {
  answer = () => stream(['plan', plan()], ['progress', progress('Sel')], ['progress', progress('am')], ['proposal', proposal()])
  const edit = newEdit()
  await edit.ask(request, find)
  assert.deepEqual(sent, [['/api/campaigns/7/edits', { version: 3, instruction: 'kısalt', scope: { languages: ['tr'] } }]])
  assert.equal(edit.phase.value, 'ready')
  assert.deepEqual(edit.written.value.map(({ text }) => text), ['Selam'])
  assert.deepEqual(edit.proposals.value.map((one) => one.proposal_id), ['p1'])
})

test('alternatives are kept apart, and all of them have to arrive', async () => {
  answer = () => stream(['plan', plan(2)], ['progress', progress('bir')], ['progress', progress('iki', 2)], ['proposal', proposal()], ['proposal', proposal(2)])
  const edit = newEdit()
  await edit.ask(request, find)
  assert.deepEqual(edit.written.value.map(({ text }) => text), ['bir', 'iki'])
  assert.equal(edit.proposals.value.length, 2)

  answer = () => stream(['plan', plan(2)], ['proposal', proposal()])
  await edit.ask(request, find)
  assert.equal(edit.phase.value, 'idle')
  assert.match(edit.error.value, /yarıda kesildi/)
  assert.deepEqual(edit.proposals.value, [])
})

test('a text that fails leaves no half proposal', async () => {
  answer = () => stream(['plan', plan()], ['progress', progress('Sel')], ['error', { code: 'instruction_refused', details: ['fraud'] }])
  const edit = newEdit()
  await edit.ask(request, find)
  assert.equal(edit.open.value, false)
  assert.match(edit.error.value, /talimatı uygulamayı reddetti/)
  assert.deepEqual(edit.written.value, [])
})

test('nothing is asked while the campaign cannot be saved', async () => {
  const edit = newEdit()
  await edit.ask(request, async () => 'not saved')
  assert.equal(edit.error.value, 'not saved')
  assert.equal(edit.open.value, false)
  assert.deepEqual(sent, [])
})

test('an answer after giving up is ignored', async () => {
  let send: (response: Response) => void = () => {}
  answer = () => new Promise((resolve) => (send = resolve))
  const edit = newEdit()
  const asking = edit.ask(request, find)
  await new Promise((resolve) => setImmediate(resolve))
  edit.close()
  send(stream(['plan', plan()], ['proposal', proposal()]))
  await asking
  assert.equal(edit.phase.value, 'idle')
  assert.equal(edit.error.value, '')
  assert.deepEqual(edit.proposals.value, [])
})
