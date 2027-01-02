import assert from 'node:assert/strict'
import { test } from 'node:test'

import { pathOf, readRoute, sectionOf, type Route } from './routes.ts'

test('every route survives its address', () => {
  const routes: Route[] = [{ screen: 'compose' }, { screen: 'campaigns' }, { screen: 'campaign', id: '0198-ab' }]
  for (const route of routes) {
    assert.deepEqual(readRoute(pathOf(route)), route)
  }
})

test('a slash at the end does not matter', () => {
  assert.deepEqual(readRoute('/campaigns/'), { screen: 'campaigns' })
})

test('unknown addresses are not found', () => {
  for (const path of ['/settings', '/campaigns/1/edit']) {
    assert.deepEqual(readRoute(path), { screen: 'not_found' })
  }
})

test('an open campaign belongs to the list in the menu', () => {
  assert.equal(sectionOf({ screen: 'campaign', id: '7' }), 'campaigns')
  assert.equal(sectionOf({ screen: 'campaigns' }), 'campaigns')
  assert.equal(sectionOf({ screen: 'not_found' }), undefined)
})
