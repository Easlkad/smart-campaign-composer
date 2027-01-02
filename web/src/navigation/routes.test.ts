import assert from 'node:assert/strict'
import { test } from 'node:test'

import { onlySearchDiffers, pathOf, readRoute, sectionOf, type Route } from './routes.ts'

test('every route survives its address', () => {
  const routes: Route[] = [{ screen: 'compose' }, { screen: 'campaigns' }, { screen: 'campaigns', search: 'q=yeni+sezon&sort=oldest' }, { screen: 'campaign', id: '0198-ab' }]
  for (const route of routes) {
    assert.deepEqual(readRoute(new URL(pathOf(route), 'http://localhost')), route)
  }
})

test('a slash at the end does not matter', () => {
  assert.deepEqual(readRoute({ pathname: '/campaigns/', search: '' }), { screen: 'campaigns' })
})

test('unknown addresses are not found', () => {
  for (const path of ['/settings', '/campaigns/1/edit']) {
    assert.deepEqual(readRoute({ pathname: path, search: '' }), { screen: 'not_found' })
  }
})

test('an open campaign belongs to the list in the menu', () => {
  assert.equal(sectionOf({ screen: 'campaign', id: '7' }), 'campaigns')
  assert.equal(sectionOf({ screen: 'campaigns' }), 'campaigns')
  assert.equal(sectionOf({ screen: 'not_found' }), undefined)
})

test('another search stays on the list, and everything else opens a screen', () => {
  assert.equal(onlySearchDiffers({ screen: 'campaigns' }, { screen: 'campaigns', search: 'q=a' }), true)
  assert.equal(onlySearchDiffers({ screen: 'campaigns', search: 'q=a' }, { screen: 'campaigns', search: 'q=a' }), false)
  assert.equal(onlySearchDiffers({ screen: 'campaign', id: '7' }, { screen: 'campaigns', search: 'q=a' }), false)
})
