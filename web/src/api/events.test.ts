import assert from 'node:assert/strict'
import { test } from 'node:test'

import { readEvents, type ServerEvent } from './events.ts'

const sent = 'event: progress\ndata: {"text":"Şimdi 🎉"}\n\nevent: draft\ndata: {}\n\nevent: progress\ndata: half'
const received = [
  { name: 'progress', data: '{"text":"Şimdi 🎉"}' },
  { name: 'draft', data: '{}' },
]

function streamInChunks(text: string, chunkSize: number): ReadableStream<Uint8Array> {
  const bytes = new TextEncoder().encode(text)
  return new ReadableStream({
    start(controller) {
      for (let start = 0; start < bytes.length; start += chunkSize) {
        controller.enqueue(bytes.slice(start, start + chunkSize))
      }
      controller.close()
    },
  })
}

for (const chunkSize of [1, 7, 1000]) {
  test(`whole events are read from chunks of ${chunkSize} bytes`, async () => {
    const events: ServerEvent[] = []
    for await (const event of readEvents(streamInChunks(sent, chunkSize))) {
      events.push(event)
    }
    assert.deepEqual(events, received)
  })
}

test('a broken connection is reported as an interruption', async () => {
  const broken = new ReadableStream<Uint8Array>({
    start: (controller) => controller.error(new TypeError('network error')),
  })
  await assert.rejects(readEvents(broken).next(), { code: 'interrupted' })
})
