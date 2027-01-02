import assert from 'node:assert/strict'
import { afterEach, mock, test } from 'node:test'
import { effectScope, nextTick, ref } from 'vue'

import type { Revision } from './history.ts'
import { createRevisions, useComparison } from './useRevisions.ts'

afterEach(() => mock.restoreAll())

function revision(version: number): Revision {
  return { version, at: '', by: null, rule: { conditions: [] }, texts: [], angle_b: version > 1 ? 'urgency' : '' }
}

async function settle() {
  await nextTick()
  await new Promise((resolve) => setImmediate(resolve))
}

test('a version is loaded once, but again after a failure', async () => {
  let online = false
  let requests = 0
  mock.method(globalThis, 'fetch', async () => {
    requests++
    if (!online) throw new TypeError('offline')
    return Response.json(revision(1))
  })
  const load = createRevisions('7')
  await assert.rejects(load(1))
  online = true
  await Promise.all([load(1), load(1)])
  assert.equal(requests, 2)
})

test('the comparison follows the versions, and a late answer does not replace a newer one', async () => {
  const answers = new Map<number, (revision: Revision) => void>()
  const load = (version: number) => new Promise<Revision>((resolve) => answers.set(version, resolve))
  const after = ref(2)
  const scope = effectScope()
  const { revisions, comparison } = scope.run(() => useComparison(load, () => [1, after.value]))!
  const answerFirst = answers.get(1)!
  after.value = 3
  await settle()
  answers.get(1)!(revision(1))
  answers.get(3)!(revision(3))
  await settle()
  answerFirst(revision(1))
  answers.get(2)!(revision(2))
  await settle()
  assert.deepEqual(revisions.value?.map(({ version }) => version), [1, 3])
  assert.deepEqual(comparison.value?.differences.map(({ name }) => name), ['B metninin yaklaşımı'])
  scope.stop()
})
