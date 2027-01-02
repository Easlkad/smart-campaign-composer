import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope, type EffectScope } from 'vue'

import { holdRequests, releaseRequests } from '../api/http.ts'
import type { Campaign, Draft } from './campaign.ts'
import { useCampaign } from './useCampaign.ts'

const origin = { brief: 'brief', language: 'tr', unsupported: [] }

function draft(sms: string): Draft {
  return { rule: { conditions: [] }, languages: ['tr'], texts: [{ language: 'tr', variant: 'a', sms, email_subject: '', email_body: '', written_for: null, edited: false, recheck: false }], angle_b: '' }
}

/** Behaves like the api: it checks the version and raises it. */
class FakeServer {
  campaign: Campaign | undefined
  requests: string[] = []
  offline = false
  /** Why the server refuses a restore. */
  refusal = ''
  /** The next answer waits for this. */
  held: Promise<void> | undefined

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
    if (path.endsWith('/restore')) {
      if (body.approval_requested_at !== campaign.approval_requested_at) return Response.json({ code: 'approval_request_changed' }, { status: 409 })
      if (this.refusal) return Response.json({ code: this.refusal }, { status: 422 })
      this.campaign = { ...campaign, ...draft(`version ${body.from_version}`), approval_requested_at: null, version: campaign.version + 1 }
    } else if (path.endsWith('/edits/accept')) {
      if (body.approval_requested_at !== campaign.approval_requested_at) return Response.json({ code: 'approval_request_changed' }, { status: 409 })
      if (this.refusal) return Response.json({ code: this.refusal }, { status: 404 })
      this.campaign = { ...campaign, ...draft(`proposal ${body.proposal_id}`), approval_requested_at: null, version: campaign.version + 1 }
    } else if (path.endsWith('/approve')) {
      this.campaign = { ...campaign, approved_at: '2026-12-28T10:00:00Z', gaps_accepted: body.gaps_accepted, fallbacks_accepted: body.fallbacks_accepted, scheduled_at: body.scheduled_at }
    } else if (path.endsWith('/request-approval')) {
      this.campaign = { ...campaign, approval_requested_at: '2026-12-28T09:00:00Z' }
    } else if (options.method === 'PUT') {
      if (body.approval_requested_at !== campaign.approval_requested_at) return Response.json({ code: 'approval_request_changed' }, { status: 409 })
      this.campaign = { ...campaign, ...body, approval_requested_at: null, version: campaign.version + 1 }
    }
    const answer = Response.json(this.campaign)
    const held = this.held
    this.held = undefined
    await held
    return answer
  }

  /** Holds the next answer back until the returned function is called. */
  hold(): () => void {
    let release = () => {}
    this.held = new Promise((resolve) => (release = resolve))
    return release
  }
}

/** Lets everything happen that does not wait for an answer. */
function settle(): Promise<void> {
  return new Promise((resolve) => setImmediate(resolve))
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

test('a restore saves the last edit before, so that it stays in the history', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  campaign.saveSoon(draft('b'))

  assert.deepEqual(await campaign.restore(1), { error: '', changed: true })
  assert.deepEqual(server.requests.slice(1), ['PUT /api/campaigns/7', 'POST /api/campaigns/7/restore'])
  assert.equal(campaign.saved.value?.texts[0]?.sms, 'version 1')
  assert.equal(campaign.upToDate.value, true)
})

test('nothing is restored while the last edit cannot be saved', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.offline = true
  campaign.saveSoon(draft('b'))

  const result = await campaign.restore(1)
  assert.match(result.error, /kaydedilemediği/)
  assert.equal(campaign.unsaved.value?.texts[0]?.sms, 'b')
  assert.equal(server.requests.some((request) => request.endsWith('/restore')), false)
})

test('a restore from an old tab changes nothing', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.campaign = { ...server.campaign!, ...draft('of somebody else'), version: 2 }

  const result = await campaign.restore(1)
  assert.notEqual(result.error, '')
  assert.equal(result.changed, false)
  assert.equal(campaign.outdated.value, true)
  assert.equal(server.campaign.texts[0]?.sms, 'of somebody else')
})

test('a restore that the server refuses leaves the campaign usable', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.refusal = 'invalid_rule'

  assert.match((await campaign.restore(1)).error, /hedef kitlesi artık geçerli değil/)
  assert.equal(campaign.error.value, '')
  assert.equal(campaign.upToDate.value, true)
})

test('an edit during a restore waits for it', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))

  const answer = server.hold()
  const restoring = campaign.restore(1)
  await settle()
  campaign.saveSoon(draft('b'))
  const saving = campaign.saveNow()
  await settle()
  answer()
  assert.equal(await saving, true)
  await restoring
  assert.deepEqual(server.requests.slice(1), ['POST /api/campaigns/7/restore', 'PUT /api/campaigns/7'])
  assert.equal(campaign.saved.value?.version, 3)
})

test('a refresh learns of a request, but does not take over the edit of somebody else', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.campaign = { ...server.campaign!, approval_requested_at: '2026-12-28T09:00:00Z' }
  assert.equal(await campaign.refresh(), '')
  assert.equal(campaign.saved.value?.approval_requested_at, '2026-12-28T09:00:00Z')

  server.campaign = { ...server.campaign, version: 2 }
  assert.notEqual(await campaign.refresh(), '')
  assert.equal(campaign.outdated.value, true)
  assert.equal(campaign.saved.value?.version, 1)
})

test('a refresh does not mistake the own edit for one of somebody else', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))

  const answer = server.hold()
  const refreshing = campaign.refresh()
  await settle()
  campaign.saveSoon(draft('b'))
  await campaign.save()
  answer()
  assert.equal(await refreshing, '')
  assert.equal(campaign.outdated.value, false)
})

test('a restore ends only the request that the page shows', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  // A Date would lose the microseconds, and the server would not know the time again.
  const requestedAt = '2026-12-28T09:00:00.123456Z'
  server.campaign = { ...server.campaign!, approval_requested_at: requestedAt }

  const result = await campaign.restore(1)
  assert.match(result.error, /onaya gönderildi/)
  assert.equal(server.campaign.version, 1)
  assert.equal(campaign.saved.value?.approval_requested_at, requestedAt)
  assert.equal(campaign.outdated.value, false)

  assert.deepEqual(await campaign.restore(1), { error: '', changed: true })
  assert.equal(server.campaign.approval_requested_at, null)
})

test('an edit does not end a request that the person has not seen', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.campaign = { ...server.campaign!, approval_requested_at: '2026-12-28T09:00:00.123456Z' }

  campaign.saveSoon(draft('b'))
  await campaign.save()
  assert.equal(campaign.requestInTheWay.value, true)
  assert.equal(campaign.saved.value?.approval_requested_at, '2026-12-28T09:00:00.123456Z')
  assert.equal(server.campaign.version, 1)

  // Neither more typing nor leaving the page decides for the person.
  const requestsSoFar = server.requests.length
  campaign.saveSoon(draft('c'))
  assert.equal(await campaign.saveNow(), false)
  assert.equal(server.requests.length, requestsSoFar)
  assert.equal(campaign.unsaved.value?.texts[0]?.sms, 'c')

  await campaign.retry()
  assert.equal(server.campaign.texts[0]?.sms, 'c')
  assert.equal(server.campaign.approval_requested_at, null)
  assert.equal(campaign.requestInTheWay.value, false)
  assert.equal(campaign.upToDate.value, true)
})

test('leaving the page does not end a request that the person has not decided about', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.campaign = { ...server.campaign!, approval_requested_at: '2026-12-28T09:00:00Z' }
  campaign.saveSoon(draft('b'))
  await campaign.save()

  const requestsSoFar = server.requests.length
  scope.stop()
  await settle()
  assert.equal(server.requests.length, requestsSoFar)
})

test('an accepted proposal replaces the draft, but ends no request that nobody has seen', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.campaign = { ...server.campaign!, approval_requested_at: '2026-12-28T09:00:00.123456Z' }

  assert.match((await campaign.accept('p1')).error, /Kabul ederseniz bu talep düşer/)
  assert.equal(server.campaign.version, 1)
  assert.deepEqual(await campaign.accept('p1'), { error: '', changed: true })
  assert.equal(campaign.saved.value?.texts[0]?.sms, 'proposal p1')
})

test('a proposal that is gone leaves the campaign as it is', async () => {
  const campaign = newCampaign()
  await campaign.create(origin, draft('a'))
  server.refusal = 'proposal_not_found'
  assert.match((await campaign.accept('p1')).error, /süresi doldu/)
  assert.equal(campaign.upToDate.value, true)
  assert.equal(campaign.saved.value?.texts[0]?.sms, 'a')
})
