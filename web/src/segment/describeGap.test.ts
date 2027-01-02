import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeGap } from './describeGap.ts'
import type { Gap, Rule } from './rule.ts'

const rule: Rule = {
  conditions: [
    { type: 'city', cities: ['Ankara'] },
    { type: 'orders', count: { min: 1 }, within_days: 60 },
  ],
}

function describe(gap: Partial<Gap>) {
  const { replacement, effect } = describeGap({ quote: 'x', reason: 'not_selectable', replaced_by: null, effect: 'wider', ...gap }, rule)
  return `${replacement} ${effect}`.trim()
}

test('a part that was left out', () => {
  assert.equal(describe({}), 'Bu kısım uygulanmadı. Kitle genişledi: bu kısma uymayan kişiler de mesaj alır.')
})

test('a part that was replaced names the condition', () => {
  assert.equal(
    describe({ replaced_by: 1, effect: 'narrower' }),
    'Yerine daha genel olan “Sipariş: son 60 günde en az 1 kez” koşulu kullanıldı. ' +
      'Kitle daraldı: tarif ettiğiniz bazı kişiler mesaj almaz.',
  )
})

test('a part that was replaced in a group', () => {
  const grouped: Rule = { conditions: rule.conditions.slice(0, 1), any_of: [{ conditions: [{ type: 'membership', days: { max: 7 } }] }, { conditions: rule.conditions.slice(1) }] }
  const gap: Gap = { quote: 'kitap', reason: 'unknown_value', replaced_by: 2, effect: 'wider' }
  assert.match(describeGap(gap, grouped).replacement, /“Sipariş: son 60 günde en az 1 kez”/)
})

test('text that is no part of the audience', () => {
  assert.match(describe({ reason: 'instruction', effect: 'none' }), /değiştirmez/)
})

test('nothing is claimed about an edited rule', () => {
  assert.equal(
    describe({ effect: 'unchecked' }),
    'Kuralı elle değiştirdiniz; bu kısmı karşılayıp karşılamadığını kontrol edin.',
  )
})
