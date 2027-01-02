import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeEvent } from './describeEvent.ts'
import type { Changes, HistoryEvent } from './history.ts'

const base: HistoryEvent = {
  number: 17, group_start: 17, kind: 'created', version: 15, previous_version: null, saves: 1,
  began_at: '2027-01-02T10:00:00Z', at: '2027-01-02T10:00:00Z', by: { username: 'ayse', name: 'Ayşe' }, changes: null, details: {},
}

function describe(event: Partial<HistoryEvent>, testing = false): string {
  const { subject, text, detail } = describeEvent({ ...base, ...event }, testing)
  return `${subject}|${text}|${detail}`
}

function describeEdit(changes: Partial<Changes> | null, testing = false): string {
  return describeEvent({ ...base, kind: 'edited', changes: changes && { rule: false, angle_b: false, languages: false, texts: [], ...changes } }, testing).text
}

test('an edit says what it has changed', () => {
  assert.equal(describeEdit({ rule: true, texts: [{ language: 'tr', variant: 'a', change: 'edited' }, { language: 'en', variant: 'a', change: 'added' }] }), 'hedef kitleyi ve Türkçe metni değiştirdi, İngilizce metni ekledi')
  assert.equal(describeEdit({ texts: [{ language: 'tr', variant: 'a', change: 'checked' }] }), 'Türkçe metni yeniden değerlendirdi')
  assert.equal(describeEdit({ languages: true, texts: [{ language: 'de', variant: 'a', change: 'removed' }] }), 'mesaj dillerini değiştirdi, Almanca metni kaldırdı')
  assert.equal(describeEdit({ instructions: true }), 'saklanan talimatları değiştirdi')
  assert.equal(describeEdit({}), 'değişiklik yapıp geri aldı')
  assert.equal(describeEdit(null), 'kampanyayı değiştirdi')
})

test('the texts have letters only when there are two', () => {
  assert.equal(describeEdit({ texts: [{ language: 'tr', variant: 'a', change: 'edited' }] }, true), 'Türkçe A metnini değiştirdi')
  // The test may be over by now.
  assert.equal(describeEdit({ angle_b: true, texts: [{ language: 'tr', variant: 'b', change: 'removed' }] }), 'B metninin yaklaşımını değiştirdi, Türkçe B metnini kaldırdı')
})

test('an instruction is quoted with what could not be done', () => {
  const changes: Changes = { rule: true, angle_b: false, languages: false, instructions: true, texts: [] }
  const details = { instruction: 'İzmir’i ekle, yarın gönder', unfulfilled: ['yarın gönder'] }
  assert.equal(describe({ kind: 'instructed', changes, details }), 'Ayşe|talimatla hedef kitleyi değiştirdi|Sürüm 15 · Talimat: “İzmir’i ekle, yarın gönder” · Yapılamayan: “yarın gönder”')
})

test('a group names its versions', () => {
  assert.equal(describe({ kind: 'edited', saves: 14 }), 'Ayşe|kampanyayı değiştirdi|14 kayıt · sürüm 2–15')
  assert.equal(describe({ kind: 'edited' }), 'Ayşe|kampanyayı değiştirdi|Sürüm 15')
})

test('an approval names only what was accepted', () => {
  assert.equal(describe({ kind: 'approved', details: { gaps_accepted: false, groups_accepted: true, fallbacks_accepted: ['en'] } }), 'Ayşe|onayladı|Sürüm 15 · Kabul edilen: hedef kitledeki “veya” ve ana dildeki metni alacak diller (İngilizce)')
  assert.equal(describe({ kind: 'approved' }), 'Ayşe|onayladı|Sürüm 15')
})

test('nobody is known, or the kind is not', () => {
  assert.equal(describe({ kind: 'stopped', by: null }), 'Bilinmeyen kişi|gönderimi durdurdu|Sürüm 15')
  assert.equal(describe({ kind: 'archived' }), '|Kampanyada bir işlem yapıldı|Yapan: Ayşe')
  assert.equal(describe({ kind: 'archived', by: null }), '|Kampanyada bir işlem yapıldı|')
})
