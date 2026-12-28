import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeCondition } from './describeCondition.ts'
import type { Condition } from './rule.ts'

const examples: [Condition, string, string][] = [
  [{ type: 'city', cities: ['İstanbul', 'Ankara'] }, 'Şehir', 'İstanbul veya Ankara'],
  [{ type: 'carts', count: { min: 1 }, within_days: 30 }, 'Sepete ekleme', 'son 30 günde en az 1 kez'],
  [{ type: 'orders', count: { max: 0 }, within_days: 30 }, 'Sipariş', 'son 30 günde hiç'],
  [{ type: 'orders', count: { max: 0 }, within_days: 3650 }, 'Sipariş', 'bugüne kadar hiç'],
  [{ type: 'orders', count: { min: 3, max: 3 }, within_days: 90, category: 'Ayakkabı' }, 'Sipariş', 'son 90 günde tam 3 kez (Ayakkabı)'],
  [{ type: 'total_spent', amount_try: { min: 1000, max: 5000 }, within_days: 7 }, 'Toplam harcama', 'son 7 günde 1.000-5.000 TL'],
  [{ type: 'membership', days: { max: 30 } }, 'Üyelik süresi', 'en fazla 30 gün'],
]

for (const [condition, label, value] of examples) {
  test(value, () => {
    assert.deepEqual(describeCondition(condition), { label, value })
  })
}
