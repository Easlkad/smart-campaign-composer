import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describePeople } from './describePeople.ts'

const ayse = { username: 'ayse', name: 'Ayşe' }
const mehmet = { username: 'mehmet', name: 'Mehmet' }

test('only the people who are known are named', () => {
  assert.equal(describePeople({ created_by: ayse, approval_requested_by: ayse, approved_by: mehmet, stopped_by: ayse }), 'Oluşturan: Ayşe · Onaya gönderen: Ayşe · Onaylayan: Mehmet · Durduran: Ayşe')
  assert.equal(describePeople({ created_by: null, approval_requested_by: null, approved_by: mehmet, stopped_by: null }), 'Onaylayan: Mehmet')
  assert.equal(describePeople({ created_by: null, approval_requested_by: null, approved_by: null, stopped_by: null }), '')
})
