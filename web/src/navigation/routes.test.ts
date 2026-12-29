import assert from 'node:assert/strict'
import { test } from 'node:test'

import { pathOf, readRoute, type Route } from './routes.ts'

test('every route survives its address', () => {
  const routes: Route[] = [{ screen: 'compose' }, { screen: 'campaign', id: '0198-ab' }]
  for (const route of routes) {
    assert.deepEqual(readRoute(pathOf(route)), route)
  }
})

test('a slash at the end does not matter', () => {
  assert.deepEqual(readRoute('/campaigns/1/'), { screen: 'campaign', id: '1' })
})

test('unknown addresses are not found', () => {
  for (const path of ['/settings', '/campaigns/1/edit']) {
    assert.deepEqual(readRoute(path), { screen: 'not_found' })
  }
})
