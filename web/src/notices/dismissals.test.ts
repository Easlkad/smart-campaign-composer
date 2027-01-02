import assert from 'node:assert/strict'
import { test } from 'node:test'

import { createDismissals } from './dismissals.ts'
import { noticeId } from './noticeId.ts'

function newStorage(saved: string | null = null) {
  return { getItem: () => saved, setItem: (_key: string, value: string) => void (saved = value) }
}

test('a closed notice stays closed after a reload', () => {
  const storage = newStorage()
  createDismissals(() => storage).dismiss('mock')
  const reloaded = createDismissals(() => storage)
  assert.equal(reloaded.isDismissed('mock'), true)
  assert.equal(reloaded.isDismissed('other'), false)
})

test('only closed notices of this screen are counted and shown again', () => {
  const notices = createDismissals(() => newStorage())
  notices.dismiss('here')
  notices.dismiss('elsewhere')
  notices.present.set(Symbol(), 'here')
  notices.present.set(Symbol(), 'open')
  assert.deepEqual(notices.hidden.value, ['here'])
  notices.restoreHidden()
  assert.deepEqual(notices.hidden.value, [])
  assert.equal(notices.isDismissed('elsewhere'), true)
})

test('only the newest are remembered', () => {
  const notices = createDismissals(() => newStorage())
  for (let number = 0; number <= 200; number++) {
    notices.dismiss(String(number))
  }
  assert.deepEqual([notices.isDismissed('0'), notices.isDismissed('1'), notices.isDismissed('200')], [false, true, true])
})

test('another user starts without the closed notices of the last one', () => {
  const storage = newStorage()
  const notices = createDismissals(() => storage)
  notices.dismiss('mock')
  notices.forgetAll()
  assert.equal(notices.isDismissed('mock'), false)
  assert.equal(createDismissals(() => storage).isDismissed('mock'), false)
})

test('broken or blocked storage does not stop the page', () => {
  for (const saved of ['{', '{"a":1}', 'null', '[1]']) {
    assert.equal(createDismissals(() => newStorage(saved)).isDismissed('1'), false)
  }
  const blocked = createDismissals(() => {
    throw new Error('denied')
  })
  blocked.dismiss('mock')
  assert.equal(blocked.isDismissed('mock'), true)
})

test('a notice about another text is another notice', () => {
  const id = noticeId('discount', 'brief', 'tr', '%30')
  assert.equal(noticeId('discount', 'brief', 'tr', '%30'), id)
  assert.notEqual(noticeId('discount', 'brief', 'tr', '%40'), id)
  assert.notEqual(noticeId('discount', 'brieft', 'r', '%30'), id)
})
