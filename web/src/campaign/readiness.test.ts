import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { ContentDraft } from '../content/content.ts'
import { findReadiness } from './readiness.ts'

const review: ContentDraft = {
  content: { sms: '', email_subject: '', email_body: '' },
  sizes: {} as ContentDraft['sizes'],
  sms_size: { encoding: 'GSM-7', parts: 1 },
  problems: [],
  warnings: [],
  previews: [],
  outdated: false,
}
const finished = { reviews: [review, review], writing: false, outdated: false, upToDate: true, failed: false, editing: false, unclearOr: false, briefChanged: false }

test('only a finished campaign can be approved', () => {
  assert.equal(findReadiness(finished), 'ready')
  assert.equal(findReadiness({ ...finished, briefChanged: true }), 'brief_changed')
  assert.equal(findReadiness({ ...finished, editing: true }), 'editing')
  assert.equal(findReadiness({ ...finished, unclearOr: true }), 'unclear_or')
  assert.equal(findReadiness({ ...finished, failed: true }), 'failed')
  assert.equal(findReadiness({ ...finished, writing: true }), 'busy')
  assert.equal(findReadiness({ ...finished, upToDate: false }), 'busy')
  assert.equal(findReadiness({ ...finished, outdated: true }), 'outdated')
  assert.equal(findReadiness({ ...finished, outdated: true, writing: true }), 'busy')
  assert.equal(findReadiness({ ...finished, reviews: [review, undefined] }), 'busy')
  assert.equal(findReadiness({ ...finished, reviews: [review, { ...review, problems: [{ path: 'sms', code: 'empty', value: '' }] }] }), 'invalid')
})
