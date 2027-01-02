import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { User } from '../session/user.ts'
import { findApprovalStep, isRequested } from './approvalStep.ts'
import type { Campaign } from './campaign.ts'

const marketer: User = { username: 'ayse', name: 'Ayşe', role: 'marketer', can_approve: false }
const approver: User = { username: 'mehmet', name: 'Mehmet', role: 'approver', can_approve: true }

function campaignOf(creator: User | null, requested = false) {
  return { created_by: creator, approval_requested_at: requested ? '2027-01-02T10:00:00Z' : null, approved_at: null, declined: '' } as Campaign
}

test('whoever may not approve asks for it and waits', () => {
  assert.equal(findApprovalStep(marketer, undefined), 'request')
  assert.equal(findApprovalStep(marketer, campaignOf(marketer)), 'request')
  assert.equal(findApprovalStep(marketer, campaignOf(marketer, true)), 'wait')
})

test('an approver needs a request only for the campaigns of others', () => {
  assert.equal(findApprovalStep(approver, undefined), 'approve')
  assert.equal(findApprovalStep(approver, campaignOf(approver)), 'approve')
  assert.equal(findApprovalStep(approver, campaignOf(marketer)), 'request')
  assert.equal(findApprovalStep(approver, campaignOf(null)), 'request')
  assert.equal(findApprovalStep(approver, campaignOf(marketer, true)), 'approve')
})

test('a campaign waits only until it is decided', () => {
  const requested = campaignOf(marketer, true)
  assert.equal(isRequested(requested), true)
  assert.equal(isRequested({ ...requested, approved_at: '2027-01-02T11:00:00Z' }), false)
  assert.equal(isRequested({ ...requested, declined: 'fraud' }), false)
})
