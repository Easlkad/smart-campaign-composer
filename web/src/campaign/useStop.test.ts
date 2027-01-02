import assert from 'node:assert/strict'
import { afterEach, mock, test } from 'node:test'

import { useStop } from './useStop.ts'

afterEach(() => mock.restoreAll())

test('a failed stop can be repeated', async () => {
  let online = false
  const requests: string[] = []
  mock.method(globalThis, 'fetch', async (path: string, options: RequestInit) => {
    requests.push(`${options.method} ${path}`)
    if (!online) {
      throw new TypeError('offline')
    }
    return Response.json({ stopped_by: { username: 'ayse', name: 'Ayşe' } })
  })
  const { stopped, stoppedBy, stopping, error, stop } = useStop('7', false)

  await stop()
  assert.equal(stopped.value, false)
  assert.notEqual(error.value, '')

  online = true
  const answer = stop()
  assert.equal(stopping.value, true)
  await answer
  assert.deepEqual([stopped.value, stopping.value, error.value], [true, false, ''])
  assert.equal(stoppedBy.value?.name, 'Ayşe')
  assert.deepEqual(requests, ['POST /api/campaigns/7/stop', 'POST /api/campaigns/7/stop'])
})
