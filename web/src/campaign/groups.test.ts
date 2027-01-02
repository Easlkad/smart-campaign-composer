import assert from 'node:assert/strict'
import { test } from 'node:test'

import { groupCampaigns } from './groups.ts'
import type { CampaignState, CampaignSummary } from './summary.ts'

const draft: CampaignSummary = {
  id: 'draft', state: 'draft', brief: 'x', created_at: '', created_by: null, approval_requested_at: null, approval_requested_by: null, approved_at: null, scheduled_at: null, stopped_at: null,
  declined: '', started: false, messages: 0, waiting: 0, sent: 0,
}

function inState(state: CampaignState, id: string = state): CampaignSummary {
  return { ...draft, id, state }
}

function idsOf(campaigns: CampaignSummary[]) {
  return campaigns.map(({ id }) => id)
}

test('campaigns are grouped by what is left to happen', () => {
  const { active, requested, waiting, past } = groupCampaigns([
    draft,
    { ...inState('requested', 'new request'), approval_requested_at: '2027-01-02T10:00:00Z' },
    { ...inState('requested', 'old request'), approval_requested_at: '2027-01-01T10:00:00Z' },
    { ...inState('sending', 'approved request'), approval_requested_at: '2027-01-01T10:00:00Z' },
    inState('sending'),
    inState('scheduled'),
    inState('stopping'),
    inState('finished'),
    inState('stopped'),
    inState('cancelled'),
    inState('declined'),
  ])
  assert.deepEqual(idsOf(active), ['approved request', 'sending', 'stopping'])
  assert.deepEqual(idsOf(requested), ['old request', 'new request'])
  assert.deepEqual(idsOf(waiting), ['draft', 'scheduled'])
  assert.deepEqual(idsOf(past), ['finished', 'stopped', 'cancelled', 'declined'])
})

test('a group without campaigns is empty', () => {
  assert.deepEqual(groupCampaigns([]), { active: [], requested: [], waiting: [], past: [] })
})
