import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope, type EffectScope } from 'vue'

import type { Rule } from '../segment/rule.ts'
import type { Content } from './content.ts'
import { useTexts } from './useTexts.ts'

const everyone: Rule = { conditions: [] }
const task = { brief: 'brief', rule: everyone, main_language: 'tr' }

function contentOf(sms: string): Content {
  return { sms, email_subject: '', email_body: '' }
}

function draftOf(content: Content) {
  return { content, sizes: {}, sms_size: { encoding: 'GSM-7', parts: 1 }, problems: [], warnings: [], previews: [] }
}

/** Writes "text in <language>" and fails for the languages that are down. */
class FakeServer {
  down = new Set<string>()
  requests: string[] = []

  fetch = async (path: string, options: RequestInit): Promise<Response> => {
    const { language, main_language, content } = JSON.parse(options.body as string)
    this.requests.push(`${path} ${language} of ${main_language}`)
    if (path.endsWith('/check')) {
      return Response.json(draftOf(content))
    }
    if (this.down.has(language)) {
      return Response.json({ code: 'llm_unavailable' }, { status: 502 })
    }
    return new Response(`event: draft\ndata: ${JSON.stringify(draftOf(contentOf(`text in ${language}`)))}\n\n`)
  }
}

let server: FakeServer
let scope: EffectScope

beforeEach(() => {
  server = new FakeServer()
  scope = effectScope()
  mock.method(globalThis, 'fetch', server.fetch)
})

afterEach(() => {
  scope.stop()
  mock.restoreAll()
})

function newTexts() {
  return scope.run(() => useTexts())!
}

test('every language gets its own text', async () => {
  const texts = newTexts()
  await texts.writeAll(task, ['tr', 'en'])
  assert.deepEqual(texts.copyTexts().map(({ language, sms }) => [language, sms]), [['tr', 'text in tr'], ['en', 'text in en']])
  assert.equal(texts.current.value?.language, 'tr', 'the main text is shown first')
})

test('a language that fails is not replaced and can be tried again', async () => {
  const texts = newTexts()
  server.down.add('en')
  await texts.writeAll(task, ['tr', 'en'])
  assert.deepEqual(texts.copyTexts().map((text) => text.language), ['tr'])
  assert.deepEqual(texts.states.value.map(({ phase, error }) => [phase, error !== '']), [['editing', false], ['empty', true]])

  server.down.clear()
  server.requests = []
  await texts.write('en')
  assert.deepEqual(server.requests, ['/api/content/compose en of tr'], 'the other text is left alone')
  assert.deepEqual(texts.copyTexts().map((text) => text.language), ['tr', 'en'])
})

test('an edit changes only the text on the screen', async () => {
  const texts = newTexts()
  await texts.writeAll(task, ['tr', 'en'])
  texts.selected.value = 'en'
  texts.edit('sms', 'edited')
  assert.deepEqual(texts.copyTexts().map((text) => text.sms), ['text in tr', 'edited'])
  assert.deepEqual(texts.states.value.map((state) => state.review === undefined), [false, true])
})

test('another audience may need another language', async () => {
  const texts = newTexts()
  await texts.restore(task, [{ language: 'tr', ...contentOf('saved') }], ['tr'])
  await texts.changeRule({ conditions: [{ type: 'city', cities: ['Ankara'] }] }, ['tr', 'en'])
  assert.deepEqual(texts.states.value.map(({ language, phase, forOldRule }) => [language, phase, forOldRule]), [
    ['tr', 'editing', true], ['en', 'empty', false],
  ])

  await texts.write('en')
  await texts.changeRule(everyone, ['tr'])
  assert.equal(texts.copyTexts().length, 2, 'a finished text is kept, although nobody needs it now')
})

test('a saved campaign shows the text that it still needs', async () => {
  const texts = newTexts()
  await texts.restore(task, [{ language: 'tr', ...contentOf('saved') }], ['tr', 'en'])
  assert.deepEqual(texts.states.value.map(({ language, phase }) => [language, phase]), [['tr', 'editing'], ['en', 'empty']])
  assert.equal(texts.states.value[0]?.review !== undefined, true)
})
