import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope, nextTick, shallowRef, type EffectScope } from 'vue'

import type { Audience, Rule } from './rule.ts'
import { useAudiencePreview } from './useAudiencePreview.ts'

const current: Audience = { total: 100, sms: 0, email: 0, languages: [] }
const members = (days: number): Rule => ({ conditions: [{ type: 'membership', days: { min: days } }] })

/** Answers with the days of the rule as the count, as soon as the test says so. */
let answers: { days: number; signal: AbortSignal; send: (status?: number) => void }[]
let scope: EffectScope

beforeEach(() => {
  answers = []
  scope = effectScope()
  mock.timers.enable({ apis: ['setTimeout'] })
  mock.method(globalThis, 'fetch', (_path: string, { body, signal }: RequestInit) => {
    const days = JSON.parse(body as string).rule.conditions[0].days.min
    return new Promise<Response>((resolve) => {
      const send = (status = 200) => resolve(Response.json({ ...current, total: days }, { status }))
      answers.push({ days, signal: signal!, send })
    })
  })
})

afterEach(() => {
  scope.stop()
  mock.timers.reset()
  mock.restoreAll()
})

function startPreview() {
  const rule = shallowRef<Rule | undefined>(members(1))
  const preview = scope.run(() => useAudiencePreview(() => rule.value, 'tr', current))!
  const edit = async (edited: Rule | undefined, wait = 500) => {
    rule.value = edited
    await nextTick()
    mock.timers.tick(wait)
  }
  const shown = async () => {
    await new Promise((resolve) => setImmediate(resolve))
    return [preview.phase.value, preview.audience.value.total]
  }
  return { edit, shown }
}

test('only the rule at the end of typing is counted', async () => {
  const { edit, shown } = startPreview()
  await edit(members(3), 499)
  await edit(members(30), 499)
  assert.equal(answers.length, 0)
  assert.deepEqual(await shown(), ['counting', 100])
  mock.timers.tick(1)
  assert.deepEqual(answers.map(({ days }) => days), [30])
  answers[0]!.send()
  assert.deepEqual(await shown(), ['counted', 30])
})

test('a late answer for an older rule is ignored', async () => {
  const { edit, shown } = startPreview()
  await edit(members(2))
  await edit(members(3))
  assert.equal(answers[0]!.signal.aborted, true)
  answers[1]!.send()
  answers[0]!.send()
  assert.deepEqual(await shown(), ['counted', 3])
})

test('a rule with a mistake is not counted', async () => {
  const { edit, shown } = startPreview()
  await edit(members(2), 100)
  await edit(undefined)
  assert.equal(answers.length, 0)
  assert.deepEqual(await shown(), ['invalid', 100])
})

test('the original rule needs no new count', async () => {
  const { edit, shown } = startPreview()
  await edit(members(2))
  answers[0]!.send()
  await shown()
  await edit(members(1))
  assert.equal(answers.length, 1)
  assert.deepEqual(await shown(), ['unchanged', 100])
})

test('a failed count keeps the last number and nothing is asked after closing', async () => {
  const { edit, shown } = startPreview()
  await edit(members(2))
  answers[0]!.send(500)
  assert.deepEqual(await shown(), ['failed', 100])
  await edit(members(3), 100)
  scope.stop()
  mock.timers.tick(500)
  assert.equal(answers.length, 1)
})
