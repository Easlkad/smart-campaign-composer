import assert from 'node:assert/strict'
import { test } from 'node:test'

import { createTheme } from './theme.ts'

function newStorage(saved: string | null = null) {
  return { getItem: () => saved, setItem: (_key: string, value: string) => void (saved = value) }
}

function newRoot(): { dataset: DOMStringMap } {
  return { dataset: {} }
}

test('a chosen theme is kept after a reload', () => {
  const storage = newStorage()
  const root = newRoot()
  createTheme(() => storage, () => root).choose('dark')
  assert.equal(root.dataset.theme, 'dark')
  assert.equal(createTheme(() => storage, newRoot).theme.value, 'dark')
})

test('the system decides again once that is chosen', () => {
  const root = newRoot()
  const { theme, choose } = createTheme(() => newStorage('light'), () => root)
  choose('light')
  choose('system')
  assert.equal(theme.value, 'system')
  assert.equal('theme' in root.dataset, false)
})

test('an unknown saved value means the system', () => {
  assert.equal(createTheme(() => newStorage('blue'), newRoot).theme.value, 'system')
})

test('a browser that keeps nothing can still change the theme', () => {
  const blocked = () => {
    throw new Error('blocked')
  }
  const root = newRoot()
  const { theme, choose } = createTheme(blocked, () => root)
  choose('dark')
  assert.deepEqual([theme.value, root.dataset.theme], ['dark', 'dark'])
})
