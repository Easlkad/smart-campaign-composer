import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Progress } from '../progress/progress.ts'
import { listMilestones } from './milestones.ts'

const ayse = { username: 'ayse', name: 'Ayşe' }
const mehmet = { username: 'mehmet', name: 'Mehmet' }
const now = new Date('2027-01-02T12:00:00Z')
const draft = {
  created_at: '2027-01-02T10:00:00Z', created_by: ayse, approval_requested_at: null, approval_requested_by: null,
  approved_at: null, approved_by: null, scheduled_at: null, stopped_at: null, stopped_by: null,
}
const approved = { ...draft, approval_requested_at: '2027-01-02T10:20:00Z', approval_requested_by: ayse, approved_at: '2027-01-02T10:32:00Z', approved_by: mehmet }
const stopped = { ...approved, stopped_at: '2027-01-02T10:34:00Z', stopped_by: ayse }

function list(...[campaign, progress]: [typeof draft | typeof approved | typeof stopped, Progress?]) {
  return listMilestones(campaign, progress, now).map(({ label, value, detail }) => `${label}: ${value} ${detail}`)
}

function progressWith(started: boolean): Progress {
  const channel = { preparing: 5, waiting: 100, sent: 1000, failed: 1, skipped: 2, unknown: 3, reasons: {} }
  return { started, sms: channel, email: channel, variants: null, finished: false, stopped: false, stopped_at: null, stopped_by: null, finished_at: null }
}

test('only what has happened is listed', () => {
  assert.deepEqual(list(draft), ['Oluşturan: Ayşe 2 Oca 13:00'])
  assert.deepEqual(list(stopped), ['Oluşturan: Ayşe 2 Oca 13:00', 'Onaya gönderen: Ayşe 2 Oca 13:20', 'Onaylayan: Mehmet 2 Oca 13:32', 'Durduran: Ayşe 2 Oca 13:34'])
})

test('a stop before the start is a cancellation', () => {
  const labels = (scheduled_at: string) => listMilestones({ ...stopped, scheduled_at }, undefined, now).map(({ label }) => label)
  assert.equal(labels('2027-01-03T07:00:00Z').at(-1), 'İptal eden')
  assert.equal(labels('2027-01-02T10:33:00Z').at(-1), 'Durduran')
})

test('the messages are counted from the start on', () => {
  assert.equal(list(approved, progressWith(false)).at(-1), 'Onaylayan: Mehmet 2 Oca 13:32')
  assert.equal(list(approved, progressWith(true)).at(-1), 'Gönderilen: 2.000 / 2.222 mesaj')
})

test('the end of the sending, and a stop by somebody else, come with the numbers', () => {
  const done = { ...progressWith(true), finished: true, finished_at: '2027-01-02T10:40:00Z' }
  assert.equal(list(approved, done).at(-2), 'Tamamlanma: 2 Oca 13:40 ')

  const ended = { ...done, stopped: true, stopped_at: '2027-01-02T10:39:00Z', stopped_by: mehmet }
  assert.deepEqual(list(approved, ended).slice(-2), ['Durduran: Mehmet 2 Oca 13:39', 'Gönderilen: 2.000 / 2.222 mesaj'])
})

test('a campaign from before there were users, and from another year', () => {
  assert.deepEqual(listMilestones({ ...draft, created_at: '2026-12-31T20:59:00Z', created_by: null }, undefined, now), [{ label: 'Oluşturan', value: 'Bilinmiyor', detail: '31 Ara 2026 23:59' }])
})
