import assert from 'node:assert/strict'
import { test } from 'node:test'

import { groupCampaigns } from './groups.ts'
import type { CampaignSummary } from './summary.ts'

const draft: CampaignSummary = {
  id: 'draft', brief: 'x', created_at: '', created_by: null, approved_at: null, scheduled_at: null, stopped_at: null,
  declined: '', started: false, messages: 0, waiting: 0, sent: 0,
}
const sending = { ...draft, id: 'sending', approved_at: '2026-01-01', started: true, messages: 3, waiting: 3 }

function idsOf(campaigns: CampaignSummary[]) {
  return campaigns.map(({ id }) => id)
}

test('campaigns are grouped by what is left to happen', () => {
  const { active, waiting, past } = groupCampaigns([
    draft,
    sending,
    { ...sending, id: 'scheduled', started: false },
    { ...sending, id: 'stopping', stopped_at: '2026-01-02' },
    { ...sending, id: 'finished', waiting: 0 },
    { ...sending, id: 'stopped', waiting: 0, stopped_at: '2026-01-02' },
    { ...sending, id: 'cancelled', started: false, stopped_at: '2026-01-02' },
    { ...draft, id: 'declined', declined: 'fraud' },
  ])
  assert.deepEqual(idsOf(active), ['sending', 'stopping'])
  assert.deepEqual(idsOf(waiting), ['draft', 'scheduled'])
  assert.deepEqual(idsOf(past), ['finished', 'stopped', 'cancelled', 'declined'])
})

test('a group without campaigns is empty', () => {
  assert.deepEqual(groupCampaigns([]), { active: [], waiting: [], past: [] })
})
