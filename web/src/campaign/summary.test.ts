import assert from 'node:assert/strict'
import { test } from 'node:test'

import { stateOf } from './summary.ts'

test('a campaign counts as stopped only when nothing is waiting anymore', () => {
  const campaign = { id: '1', brief: 'x', created_at: '', created_by: null, approval_requested_at: null, approval_requested_by: null, approved_at: null, scheduled_at: null, stopped_at: null, declined: '', started: true, messages: 3, waiting: 3, sent: 0 }
  const approved = { ...campaign, approved_at: '2026-01-01' }
  const stopped = { ...approved, stopped_at: '2026-01-02' }
  assert.equal(stateOf(campaign), 'draft')
  assert.equal(stateOf({ ...campaign, declined: 'fraud' }), 'declined')
  assert.equal(stateOf(approved), 'sending')
  assert.equal(stateOf({ ...approved, waiting: 0 }), 'finished')
  assert.equal(stateOf({ ...approved, started: false }), 'scheduled')
  assert.equal(stateOf({ ...stopped, started: false }), 'cancelled')
  assert.equal(stateOf(stopped), 'stopping')
  assert.equal(stateOf({ ...stopped, waiting: 0 }), 'stopped')
})
