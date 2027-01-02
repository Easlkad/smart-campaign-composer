// EDITORS people check a text every half second, for one of five audiences,
// while a customer is "deleted" every second (#43). TOO_LONG of ten texts are
// too long with the longest name of all customers. SESSION is the cookie of
// somebody who is signed in. Runs inside the network of
// the stack, see lengths.sh.
const http = require('http'), net = require('net')
const number = (name, fallback) => Number(process.env[name] ?? fallback)
const editors = number('EDITORS', 50), tooLong = number('TOO_LONG', 0), seconds = number('SECONDS', 10)
const agent = new http.Agent({ keepAlive: true, maxSockets: 2000 })
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

function check(body) {
  const startedAt = performance.now()
  return new Promise((resolve) => {
    const request = http.request({ host: 'api', port: 8080, path: '/content/check', method: 'POST', agent, headers: { cookie: process.env.SESSION } }, (response) => {
      response.resume()
      response.on('end', () => resolve({ ms: performance.now() - startedAt, ok: response.statusCode === 200 }))
    })
    request.on('error', () => resolve({ ms: performance.now() - startedAt, ok: false }))
    request.end(body)
  })
}

function textOf(editor) {
  const city = [null, 'Adana', 'İstanbul', 'Ankara', 'Trabzon'][editor % 5]
  const conditions = city ? [{ type: 'city', cities: [city] }] : []
  const sms = (Math.floor(editor / 5) % 10 < tooLong ? 'a'.repeat(140) : 'Selam ') + '{{first_name}}'
  return JSON.stringify({ brief: 'b', rule: { conditions }, language: 'tr', main_language: 'tr', content: { sms, email_subject: 'Konu', email_body: 'Metin' } })
}

async function main() {
  const end = Date.now() + seconds * 1000, times = []
  let failed = 0
  const redis = net.connect(6379, 'redis').on('data', () => {})
  const deleting = setInterval(() => redis.write('INCR customers:version\r\n'), 1000)
  await Promise.all(Array.from({ length: editors }, async (_, editor) => {
    await sleep(Math.random() * 500)
    while (Date.now() < end) {
      const { ms, ok } = await check(textOf(editor))
      ok ? times.push(ms) : failed++
      await sleep(Math.max(0, 500 - ms))
    }
  }))
  clearInterval(deleting)
  times.sort((a, b) => a - b)
  const at = (share) => times[Math.min(times.length - 1, Math.floor(times.length * share))].toFixed(0)
  console.log(`${editors} editors, ${tooLong} of 10 texts too long: ${times.length} checks, median ${at(0.5)} ms, p99 ${at(0.99)} ms, slowest ${at(1)} ms, failed ${failed}`)
  process.exit()
}
main()
