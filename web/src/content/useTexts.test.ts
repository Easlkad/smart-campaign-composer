import assert from 'node:assert/strict'
import { afterEach, beforeEach, mock, test } from 'node:test'
import { effectScope, type EffectScope } from 'vue'

import { holdRequests, releaseRequests } from '../api/http.ts'
import type { Rule } from '../segment/rule.ts'
import type { Content, Text } from './content.ts'
import type { Angle } from './variants.ts'
import { useTexts } from './useTexts.ts'

const everyone: Rule = { conditions: [] }
const task = { brief: 'brief', rule: everyone, main_language: 'tr', languages: ['tr', 'en'], instructions: [] }

function contentOf(sms: string): Content {
  return { sms, email_subject: '', email_body: '' }
}

const savedText: Text = { language: 'tr', variant: 'a', ...contentOf('saved'), written_for: null, edited: false, recheck: false }

function draftOf(content: Content, outdated = false) {
  return { outdated, content, sizes: {}, sms_size: { encoding: 'GSM-7', parts: 1 }, problems: [], warnings: [], previews: [] }
}

/** Writes "text in <language>", or "<angle> against <text A>", and fails for what is down. */
class FakeServer {
  down = new Set<string>()
  declining = new Set<string>()
  requests: string[] = []
  bodies: { path: string; language: string; variant: string; instructions: unknown; alternative?: { angle: string; original: Content } }[] = []
  campaigns = new Set<string>()

  fetch = async (path: string, options: RequestInit): Promise<Response> => {
    const { language, main_language, content, alternative, campaign_id, rule, written_for, variant, instructions } = JSON.parse(options.body as string)
    this.bodies.push({ path: path.slice('/api/content/'.length), language, variant, instructions, alternative })
    this.requests.push(`${path} ${language} of ${main_language}${alternative ? ' as B' : ''}`)
    if (path.endsWith('/check')) {
      return Response.json(draftOf(content, JSON.stringify(rule) !== JSON.stringify(written_for)))
    }
    this.campaigns.add(campaign_id)
    if (this.declining.has(alternative ? `${language} B` : language)) {
      return Response.json({ code: 'brief_refused', details: ['fraud'] }, { status: 422 })
    }
    if (this.down.has(alternative ? `${language} B` : language)) {
      return Response.json({ code: 'llm_unavailable' }, { status: 502 })
    }
    const text = alternative ? `${alternative.angle} against ${alternative.original.sms}` : `text in ${language}`
    return new Response(`event: draft\ndata: ${JSON.stringify(draftOf(contentOf(text)))}\n\n`)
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
  await texts.write('en', 'a')
  assert.deepEqual(server.requests, ['/api/content/compose en of tr'], 'the other text is left alone')
  assert.deepEqual(texts.copyTexts().map((text) => text.language), ['tr', 'en'])
})

test('a text that is refused in one language stops every language', async () => {
  const texts = newTexts()
  server.declining.add('en')
  await texts.writeAll(task, ['tr', 'en'])
  assert.deepEqual(texts.copyTexts(), [], 'no other language is kept')
  assert.match(texts.refusal.value, /reddetti/)

  server.declining.clear()
  await texts.writeAll(task, ['tr', 'en'])
  assert.equal(texts.refusal.value, '')
  assert.equal(texts.copyTexts().length, 2)
})

test('a refused text B takes every text with it and names the saved campaign', async () => {
  const texts = scope.run(() => useTexts(() => '7'))!
  await texts.writeAll(task, ['tr', 'en'])
  server.declining.add('en B')
  await texts.addVariant('benefit', ['tr', 'en'])
  assert.deepEqual(texts.states.value, [])
  assert.match(texts.refusal.value, /reddetti/)
  assert.deepEqual([...server.campaigns], ['7'])
})

test('an edit changes only the text on the screen', async () => {
  const texts = newTexts()
  await texts.writeAll(task, ['tr', 'en'])
  texts.select({ language: 'en' })
  texts.edit('sms', 'edited')
  assert.deepEqual(texts.copyTexts().map((text) => text.sms), ['text in tr', 'edited'])
  assert.deepEqual(texts.states.value.map((state) => state.review === undefined), [false, true])
})

test('another audience may need another language', async () => {
  const texts = newTexts()
  await texts.restore(task, { texts: [savedText], angle: '' }, ['tr'])
  await texts.changeRule({ conditions: [{ type: 'city', cities: ['Ankara'] }] }, ['tr', 'en'])
  assert.deepEqual(texts.states.value.map(({ language, phase, outdated }) => [language, phase, outdated]), [
    ['tr', 'editing', true], ['en', 'empty', false],
  ])

  await texts.write('en', 'a')
  await texts.changeRule(everyone, ['tr'])
  assert.equal(texts.copyTexts().length, 2, 'a finished text is kept, although nobody needs it now')
})

test('another choice of languages writes nothing by itself', async () => {
  const texts = newTexts()
  await texts.writeAll(task, ['tr', 'en'])
  server.requests = []
  await texts.changeLanguages(['tr', 'de'], ['tr', 'de'])
  assert.deepEqual(texts.states.value.map(({ language, phase }) => [language, phase]), [['tr', 'editing'], ['de', 'empty']])
  assert.deepEqual(server.requests, ['/api/content/check tr of tr'], 'other customers get the main text now')
})

test('a language that nobody needs keeps its text until it is taken away', async () => {
  const texts = newTexts()
  await texts.writeAll(task, ['tr', 'en'])
  await texts.changeLanguages(['tr', 'en', 'de'], ['tr'])
  assert.deepEqual(texts.copyTexts().map((text) => text.language), ['tr', 'en'])
  await texts.changeLanguages(['tr'], ['tr'])
  assert.deepEqual(texts.copyTexts().map((text) => text.language), ['tr'])
})

test('a language that comes back costs no other call', async () => {
  const texts = newTexts()
  await texts.writeAll(task, ['tr', 'en'])
  texts.select({ language: 'en' })
  texts.edit('sms', 'edited')
  await texts.changeLanguages(['tr'], ['tr'])
  await texts.changeRule({ conditions: [{ type: 'city', cities: ['Ankara'] }] }, ['tr'])
  server.requests = []
  await texts.changeLanguages(['tr', 'en'], ['tr', 'en'])
  assert.deepEqual(texts.states.value.map(({ language, content, outdated }) => [language, content.sms, outdated]), [['tr', 'text in tr', true], ['en', 'edited', true]])
  assert.equal(server.requests.some((request) => request.includes('/compose')), false)
})

test('a text for another audience stays marked until it is checked', async () => {
  const inAnkara: Rule = { conditions: [{ type: 'city', cities: ['Ankara'] }] }
  const texts = newTexts()
  await texts.writeAll(task, ['tr', 'en'])
  texts.edit('sms', 'edited')
  await texts.changeRule(inAnkara, ['tr', 'en'])
  const outdated = () => texts.states.value.map((state) => state.outdated)
  assert.deepEqual(outdated(), [true, true])

  const reopened = newTexts()
  await reopened.restore({ ...task, rule: inAnkara }, { texts: texts.copyTexts(), angle: '' }, ['tr', 'en'])
  assert.deepEqual(reopened.states.value.map(({ outdated, edited }) => [outdated, edited]), [[true, true], [true, false]])

  texts.confirm()
  assert.deepEqual(outdated(), [false, true], 'only the text on the screen was checked')
  await texts.changeRule(everyone, ['tr', 'en'])
  assert.deepEqual(outdated(), [true, false], 'the other one is right again')
  await texts.write('tr', 'a')
  assert.deepEqual(outdated(), [false, false])
})

test('a saved campaign shows the text that it still needs', async () => {
  const texts = newTexts()
  await texts.restore(task, { texts: [savedText], angle: '' }, ['tr', 'en'])
  assert.deepEqual(texts.states.value.map(({ language, phase }) => [language, phase]), [['tr', 'editing'], ['en', 'empty']])
  assert.equal(texts.states.value[0]?.review !== undefined, true)
})

function smsOf(texts: ReturnType<typeof useTexts>) {
  return texts.copyTexts().map(({ language, variant, sms }) => `${language} ${variant}: ${sms}`)
}

async function startTest(angle: Angle = 'urgency') {
  const texts = newTexts()
  await texts.writeAll(task, ['tr', 'en'])
  server.requests = []
  await texts.addVariant(angle, ['tr', 'en'])
  return texts
}

test('without a test nothing is asked for text B', async () => {
  const texts = newTexts()
  await texts.writeAll(task, ['tr', 'en'])
  assert.equal(server.requests.length, 2)
  assert.equal(texts.angle.value, '')
})

test('text B has the same angle in every language', async () => {
  const texts = await startTest()
  assert.deepEqual(server.requests, ['/api/content/compose tr of tr as B', '/api/content/compose en of tr as B'], 'text A is left alone')
  assert.deepEqual(smsOf(texts), [
    'tr a: text in tr', 'en a: text in en', 'tr b: urgency against text in tr', 'en b: urgency against text in en',
  ])
  assert.deepEqual([texts.current.value?.language, texts.current.value?.variant], ['tr', 'b'])
})

test('a missing text B can be tried again alone', async () => {
  server.down.add('en B')
  const texts = await startTest()
  assert.equal(smsOf(texts).length, 3, 'nothing takes its place')
  server.down.clear()
  server.requests = []
  await texts.write('en', 'b')
  assert.deepEqual(server.requests, ['/api/content/compose en of tr as B'])
  assert.equal(smsOf(texts).length, 4)
})

test('removing text B removes it in every language', async () => {
  const texts = await startTest()
  texts.select({ language: 'en' })
  texts.removeVariant()
  assert.deepEqual(smsOf(texts), ['tr a: text in tr', 'en a: text in en'])
  assert.deepEqual([texts.angle.value, texts.current.value?.language, texts.current.value?.variant], ['', 'en', 'a'])
})

test('writing everything again keeps the A/B test and waits for text A', async () => {
  const texts = await startTest('curiosity')
  server.requests = []
  await texts.rewriteAll(['tr', 'en'])
  assert.equal(server.requests.filter((request) => request.endsWith('as B')).length, 2)
  assert.equal(smsOf(texts).at(-1), 'en b: curiosity against text in en')
})

test('the model is not asked for a text that nobody would get', async () => {
  const texts = await startTest('curiosity')
  server.requests = []
  await texts.rewriteAll(['tr'])
  await texts.addVariant('benefit', ['tr'])
  assert.deepEqual(server.requests.filter((request) => request.includes('compose en')), [])
  assert.equal(texts.states.value.find(({ language, variant }) => language === 'en' && variant === 'a')?.phase, 'editing', 'the old text stays')
})

test('a new language needs both texts', async () => {
  const texts = newTexts()
  await texts.writeAll(task, ['tr'])
  await texts.addVariant('benefit', ['tr', 'en'])
  await texts.changeRule(everyone, ['tr', 'en'])
  await texts.write('en', 'b')
  assert.equal(smsOf(texts).length, 2, 'there is no text A to differ from yet')
  await texts.write('en', 'a')
  assert.equal(smsOf(texts).length, 4, 'text B follows text A')
})

test('a saved test is shown again', async () => {
  const texts = newTexts()
  await texts.restore(task, { texts: [savedText], angle: 'reminder' }, ['tr'])
  assert.deepEqual(texts.states.value.map(({ variant, phase }) => [variant, phase]), [['a', 'editing'], ['b', 'empty']])
})

test('writing everything again leaves edited texts alone', async () => {
  const texts = newTexts()
  await texts.writeAll(task, ['tr', 'en'])
  texts.edit('sms', 'edited')
  server.requests = []
  await texts.rewriteAll(['tr', 'en'])
  assert.deepEqual(server.requests, ['/api/content/compose en of tr'])
  assert.deepEqual(smsOf(texts), ['tr a: edited', 'en a: text in en'])

  await texts.write('tr', 'a')
  assert.deepEqual(smsOf(texts), ['tr a: text in tr', 'en a: text in en'], 'its own button replaces it')
  assert.equal(texts.states.value[0]?.edited, false)
})

test('an edited text B outlives a new text A, but has to be checked', async () => {
  const texts = await startTest()
  texts.edit('sms', 'edited B')
  await texts.write('tr', 'a')
  assert.equal(smsOf(texts)[2], 'tr b: edited B')
  assert.deepEqual(texts.copyTexts().map((text) => text.recheck), [false, false, true, false])
  texts.confirm()
  assert.equal(texts.copyTexts()[2]?.recheck, false)
})

test('text B is checked against the text A of that moment', async () => {
  const texts = newTexts()
  const savedB: Text = { ...savedText, variant: 'b', ...contentOf('saved B') }
  await texts.restore(task, { texts: [savedB, savedText], angle: 'reminder' }, ['tr'])
  const checks = () => server.bodies.splice(0).map(({ path, variant, alternative }) => [path, variant, alternative?.angle, alternative?.original.email_subject])
  assert.deepEqual(checks(), [['check', 'a', undefined, undefined], ['check', 'b', 'reminder', '']])

  texts.edit('email_subject', 'New subject')
  texts.edit('email_subject', 'Newer subject')
  await new Promise((resolve) => setTimeout(resolve, 350))
  assert.deepEqual(checks(), [['check', 'a', undefined, undefined], ['check', 'b', 'reminder', 'Newer subject']], 'the warning of text B depends on it')

  texts.edit('sms', 'New SMS')
  await new Promise((resolve) => setTimeout(resolve, 350))
  assert.deepEqual(checks(), [['check', 'a', undefined, undefined]])
  texts.select({ variant: 'b' })
  texts.edit('email_subject', 'Another one')
  await new Promise((resolve) => setTimeout(resolve, 350))
  assert.deepEqual(checks(), [['check', 'b', 'reminder', 'Newer subject']], 'an edited text B keeps its warning')
})

test('a text stays when writing it again fails', async () => {
  const texts = await startTest()
  const before = smsOf(texts)
  server.down.add('tr')
  server.requests = []
  await texts.write('tr', 'a')
  assert.deepEqual(smsOf(texts), before)
  assert.deepEqual(server.requests, ['/api/content/compose tr of tr'], 'text B still belongs to text A')
  const [first] = texts.states.value
  assert.equal(first?.error !== '' && first?.review !== undefined, true, 'the error is shown, and the text can be approved')
})

test('a failed check can be repeated, and a good one is not', async () => {
  const texts = newTexts()
  holdRequests()
  await texts.restore(task, { texts: [savedText], angle: '' }, ['tr'])
  assert.notEqual(texts.current.value?.error, '')
  releaseRequests()

  await texts.checkAgain()
  await texts.checkAgain()
  assert.equal(texts.current.value?.error, '')
  assert.notEqual(texts.current.value?.review, undefined)
  assert.equal(server.requests.length, 1)
})

const shorter = { text: 'kısalt', scope: { languages: ['tr'], channels: ['sms' as const], variants: ['a' as const] } }
const formal = { text: 'daha resmi', scope: null }

test('every request says which text it is for and brings the scopes along', async () => {
  const texts = newTexts()
  await texts.restore({ ...task, instructions: [shorter, formal] }, { texts: [savedText], angle: 'urgency' }, ['tr', 'en'])
  server.bodies = []
  await texts.write('tr', 'a') // Takes text B along.
  await texts.write('en', 'a')
  assert.deepEqual(server.bodies.map(({ path, language, variant }) => `${path} ${language} ${variant}`), ['compose tr a', 'compose tr b', 'compose en a', 'compose en b'])
  server.bodies.forEach(({ instructions }) => assert.deepEqual(instructions, [shorter, formal]))
})

test('a removed instruction reaches no later request, not even for a language that comes back', async () => {
  const texts = newTexts()
  await texts.restore({ ...task, instructions: [shorter, formal] }, { texts: [savedText, { ...savedText, language: 'en' }], angle: '' }, ['tr', 'en'])
  await texts.changeLanguages(['tr'], ['tr'])
  server.bodies = []
  await texts.removeInstruction(texts.instructions.value[0]!)
  assert.deepEqual(texts.copyTexts().map(({ sms }) => sms), ['saved'], 'the text stays as it is')
  await texts.changeLanguages(['tr', 'en'], ['tr', 'en'])
  await texts.write('en', 'a')
  await texts.addVariant('urgency', ['tr', 'en'])
  assert.equal(server.bodies.length > 5, true)
  server.bodies.forEach(({ instructions }) => assert.deepEqual(instructions, [formal]))
})

test('the next campaign starts without the instructions of the last one', async () => {
  const texts = newTexts()
  await texts.restore({ ...task, instructions: [formal] }, { texts: [savedText], angle: '' }, ['tr'])
  await texts.writeAll(task, ['tr'])
  assert.deepEqual(texts.instructions.value, [])
  assert.deepEqual(server.bodies.at(-1)?.instructions, [])
})
