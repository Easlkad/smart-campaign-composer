import assert from 'node:assert/strict'
import { test } from 'node:test'

import { initialsOf } from './describeUser.ts'

test('initials are the first and the last name in Turkish capitals', () => {
  const initials = ['Demo Pazarlamacı', ' ipek  su  ışık ', 'Ayşe'].map((name) =>
    initialsOf({ username: 'x', name, role: 'marketer', can_approve: false }),
  )
  assert.deepEqual(initials, ['DP', 'İI', 'A'])
})
