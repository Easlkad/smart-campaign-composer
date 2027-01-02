import assert from 'node:assert/strict'
import { test } from 'node:test'

import { groupCampaigns } from './groups.ts'
import type { CampaignSummary } from './summary.ts'

const draft: CampaignSummary = {
  id: 'draft', brief: 'x', created_at: '', created_by: null, approval_requested_at: null, approval_requested_by: null, approved_at: null, scheduled_at: null, stopped_at: null,
  declined: '', started: false, messages: 0, waiting: 0, sent: 0,
}
const sending = { ...draft, id: 'sending', approved_at: '2026-01-01', started: true, messages: 3, waiting: 3 }

function idsOf(campaigns: CampaignSummary[]) {
  return campaigns.map(({ id }) => id)
}

test('campaigns are grouped by what is left to happen', () => {
  const { active, requested, waiting, past } = groupCampaigns([
    draft,
    { ...draft, id: 'new request', approval_requested_at: '2027-01-02T10:00:00Z' },
    { ...draft, id: 'old request', approval_requested_at: '2027-01-01T10:00:00Z' },
    { ...sending, id: 'approved request', approval_requested_at: '2027-01-01T10:00:00Z' },
    sending,
    { ...sending, id: 'scheduled', started: false },
    { ...sending, id: 'stopping', stopped_at: '2026-01-02' },
    { ...sending, id: 'finished', waiting: 0 },
    { ...sending, id: 'stopped', waiting: 0, stopped_at: '2026-01-02' },
    { ...sending, id: 'cancelled', started: false, stopped_at: '2026-01-02' },
    { ...draft, id: 'declined', declined: 'fraud' },
  ])
  assert.deepEqual(idsOf(active), ['approved request', 'sending', 'stopping'])
  assert.deepEqual(idsOf(requested), ['old request', 'new request'])
  assert.deepEqual(idsOf(waiting), ['draft', 'scheduled'])
  assert.deepEqual(idsOf(past), ['finished', 'stopped', 'cancelled', 'declined'])
})

test('a group without campaigns is empty', () => {
  assert.deepEqual(groupCampaigns([]), { active: [], requested: [], waiting: [], past: [] })
})
