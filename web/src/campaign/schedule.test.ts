import assert from 'node:assert/strict'
import { after, test } from 'node:test'

const browserZone = process.env.TZ
after(() => {
  process.env.TZ = browserZone
})

// 23:30 in Turkey is still the afternoon in New York and already tomorrow in Tokyo.
const instant = Date.parse('2027-01-02T20:30:00Z')

for (const zone of ['Europe/Istanbul', 'America/New_York', 'Asia/Tokyo', 'UTC']) {
  test(`Turkish time is used in a browser in ${zone}`, async () => {
    process.env.TZ = zone
    assert.equal(new Intl.DateTimeFormat().resolvedOptions().timeZone, zone)
    // Formatters are made when a module is loaded, so each zone loads its own.
    const schedule = (await import(`./schedule.ts?${zone}`)) as typeof import('./schedule.ts')
    const { formatDateTime } = (await import(`../format.ts?${zone}`)) as typeof import('../format.ts')

    assert.equal(schedule.toTurkeyClock(instant), '2027-01-02T23:30')
    assert.equal(schedule.fromTurkeyClock('2027-01-02T23:30'), instant)
    assert.equal(schedule.fromTurkeyClock('2027-07-02T10:00'), Date.parse('2027-07-02T07:00:00Z'))
    assert.equal(schedule.suggestStart(instant), '2027-01-03T10:00')
    assert.equal(formatDateTime('2027-01-02T20:30:00Z'), '2 Oca 2027 23:30')
  })
}

test('a start in the past or too far ahead is explained', async () => {
  const { findStartProblem } = await import('./schedule.ts')
  assert.equal(findStartProblem('2027-01-02T23:31', instant), undefined)
  assert.match(findStartProblem('2027-01-02T23:30', instant)!, /geçmişte/)
  assert.equal(findStartProblem('2027-02-01T23:30', instant), undefined)
  assert.match(findStartProblem('2027-02-01T23:31', instant)!, /En fazla 30 gün/)
  assert.match(findStartProblem('', instant)!, /seçin/)
})
