import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope, type EffectScope } from 'vue'

import { holdRequests, releaseRequests } from '../api/http.ts'
import type { Campaign, Draft } from './campaign.ts'
import { useCampaign } from './useCampaign.ts'

const origin = { brief: 'brief', language: 'tr', unsupported: [] }

function draft(sms: string): Draft {
  return { rule: { conditions: [] }, texts: [{ language: 'tr', variant: 'a', sms, email_subject: '', email_body: '', written_for: null, edited: false, recheck: false }], angle_b: '' }
}

/** Behaves like the api: it checks the version and raises it. */
class FakeServer {
  campaign: Campaign | undefined
  requests: string[] = []
  offline = false

  fetch = async (path: string, options: RequestInit = {}): Promise<Response> => {
    this.requests.push(`${options.method ?? 'GET'} ${path}`)
    if (this.offline) {
      throw new TypeError('offline')
    }
    const body = options.body ? JSON.parse(options.body as string) : {}
    if (path === '/api/campaigns') {
      this.campaign = { ...body, id: '7', version: 1, approved_at: null, approval_requested_at: null, gaps_accepted: false, messages: { sms: 0, email: 0 } }
      return Response.json(this.campaign)
    }
    const campaign = this.campaign!
    if (body.version !== undefined && body.version !== campaign.version) {
      return Response.json({ code: 'version_conflict' }, { status: 409 })
    }
    if (path.endsWith('/approve')) {
      this.campaign = { ...campaign, approved_at: '2026-12-28T10:00:00Z', gaps_accepted: body.gaps_accepted, fallbacks_accepted: body.fallbacks_accepted, scheduled_at: body.scheduled_at }
    } else if (path.endsWith('/request-approval')) {
      this.campaign = { ...campaign, approval_requested_at: '2026-12-28T09:00:00Z' }
    } else if (options.method === 'PUT') {
      this.campaign = { ...campaign, ...body, approval_requested_at: null, version: campaign.version + 1 }
    }
    return Response.json(this.campaign)
  }
}

let server: FakeServer
let scope: EffectScope

beforeEach(() => {
  server = new FakeServer()
  scope = effectScope()
  mock.method(globalThis, 'fetch', server.fetch)
})

afterEach(() => {
  scope.stop()
  mock.restoreAll()
})

function newCampaign() {
  return scope.run(() => useCampaign())!
}

test('edits made during a save are saved after it', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))

  campaign.saveSoon(draft('b'))
  const saving = campaign.save()
  campaign.saveSoon(draft('c'))
  assert.equal(campaign.upToDate.value, false)
  await saving

  assert.equal(server.campaign?.texts[0]?.sms, 'c')
  assert.equal(campaign.saved.value?.version, 3)
  assert.equal(campaign.upToDate.value, true)
})

test('nothing is approved while an edit is not saved', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))

  campaign.saveSoon(draft('b'))
  await campaign.approve()
  assert.equal(campaign.approved.value, false)

  await campaign.save()
  await campaign.approve()
  assert.equal(campaign.approved.value, true)
})

test('a change from somewhere else stops saving and approving', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.campaign!.version = 5

  await campaign.approve()
  assert.equal(campaign.outdated.value, true)
  const requestsSoFar = server.requests.length
  campaign.saveSoon(draft('b'))
  await campaign.save()
  await campaign.approve()
  assert.equal(server.requests.length, requestsSoFar)

  await campaign.load('7')
  assert.equal(campaign.saved.value?.version, 5)
  assert.equal(campaign.upToDate.value, true)
})

test('a failed save keeps the edit for another attempt', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))

  server.offline = true
  campaign.saveSoon(draft('b'))
  await campaign.save()
  assert.notEqual(campaign.error.value, '')
  assert.equal(campaign.upToDate.value, false)

  server.offline = false
  await campaign.save()
  assert.equal(server.campaign?.texts[0]?.sms, 'b')
  assert.equal(campaign.error.value, '')
})

test('a campaign that could not be created is created by a retry', async () => {
  const campaign = newCampaign()
  server.offline = true
  await campaign.create(origin, draft('a'))
  assert.equal(campaign.upToDate.value, false)

  server.offline = false
  campaign.saveSoon(draft('b'))
  await campaign.retry('approve')
  assert.equal(server.campaign?.texts[0]?.sms, 'b')
  assert.equal(campaign.upToDate.value, true)
})

test('a failed approval can be repeated', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.offline = true
  await campaign.approve({ gapsAccepted: true, everyoneAccepted: true, groupsAccepted: true, fallbacksAccepted: ['en'], scheduledAt: '2027-01-02T07:00:00.000Z' })
  assert.equal(campaign.approved.value, false)

  server.offline = false
  await campaign.retry()
  assert.equal(campaign.approved.value, false)
  assert.equal(campaign.error.value, '')
  await campaign.retry('approve')
  assert.equal(campaign.approved.value, true)
  assert.equal(server.campaign?.gaps_accepted, true, 'the retry keeps the decision')
  assert.deepEqual(server.campaign?.fallbacks_accepted, ['en'])
  assert.equal(server.campaign?.scheduled_at, '2027-01-02T07:00:00.000Z')
})

test('the answer for an abandoned campaign is ignored', async () => {
  const campaign = newCampaign()
  const creating = campaign.create(origin, draft('a'))
  campaign.clear()
  await creating
  assert.equal(campaign.saved.value, undefined)
})

test('a retried creation uses the origin of the edited rule', async () => {
  const campaign = newCampaign()
  server.offline = true
  await campaign.create(origin, draft('a'))

  server.offline = false
  campaign.changeOrigin({ ...origin, unsupported: [{ quote: 'x', reason: 'alternative', replaced_by: null, effect: 'unchecked' }] })
  await campaign.retry('approve')
  assert.equal(server.campaign?.unsupported.length, 1)
})

test('an edit is still saved after the page was left', async () => {
  const scope = effectScope()
  const campaign = scope.run(useCampaign)!
  await campaign.create(origin, draft('a'))
  campaign.saveSoon(draft('b'))
  scope.stop()
  await new Promise((resolve) => setImmediate(resolve))
  assert.equal(server.campaign?.texts[0]?.sms, 'b')
})

test('an edit that was held back is sent only by a retry', async () => {
  mock.timers.enable({ apis: ['setTimeout'] })
  const campaign = newCampaign()
  await campaign.create(origin, draft('first'))
  holdRequests()
  campaign.saveSoon(draft('second'))
  mock.timers.tick(500)
  await new Promise(setImmediate)
  releaseRequests()
  mock.timers.tick(60_000)
  assert.deepEqual(server.requests, ['POST /api/campaigns'])
  assert.notEqual(campaign.error.value, '')

  await campaign.retry('approve')
  assert.deepEqual(server.requests, ['POST /api/campaigns', 'PUT /api/campaigns/7'])
  assert.equal(server.campaign?.texts[0]?.sms, 'second')
  assert.equal(server.campaign?.approved_at, null)
  mock.timers.reset()
})

test('a page that is left without a session sends nothing', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('first'))
  campaign.saveSoon(draft('second'))
  holdRequests()
  scope.stop()
  releaseRequests()
  assert.deepEqual(server.requests, ['POST /api/campaigns'])
})

test('saving now waits for the running save and sends the last edit', async () => {
  const campaign = newCampaign()
  void campaign.create(origin, draft('first'))
  campaign.saveSoon(draft('second'))
  assert.equal(await campaign.saveNow(), true)
  assert.equal(server.campaign?.texts[0]?.sms, 'second')

  campaign.saveSoon(draft('third'))
  server.offline = true
  assert.equal(await campaign.saveNow(), false)
})

test('a failed request for approval is repeated as a request', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.offline = true
  await campaign.request()
  assert.notEqual(campaign.error.value, '')

  server.offline = false
  await campaign.retry('request')
  assert.notEqual(campaign.saved.value?.approval_requested_at, null)
  assert.equal(campaign.approved.value, false)
})

test('a failed request never turns into an approval', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.offline = true
  await campaign.request()
  server.offline = false
  await campaign.retry('approve')
  assert.equal(campaign.approved.value, false)
  assert.equal(campaign.error.value, '')
})

test('nothing is requested while an edit is not saved', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  campaign.saveSoon(draft('b'))
  await campaign.request()
  assert.deepEqual(server.requests, ['POST /api/campaigns'])
})
