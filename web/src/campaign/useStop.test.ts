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
  const stoppers: (string | undefined)[] = []
  const { stopping, error, stop } = useStop('7', (campaign) => stoppers.push(campaign.stopped_by?.name))

  await stop()
  assert.deepEqual(stoppers, [])
  assert.notEqual(error.value, '')

  online = true
  const answer = stop()
  assert.equal(stopping.value, true)
  await answer
  assert.deepEqual([stopping.value, error.value], [false, ''])
  assert.deepEqual(stoppers, ['Ayşe'])
  assert.deepEqual(requests, ['POST /api/campaigns/7/stop', 'POST /api/campaigns/7/stop'])
})
