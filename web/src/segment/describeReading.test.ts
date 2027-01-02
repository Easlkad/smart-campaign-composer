import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compareTotals, describeReading } from './describeReading.ts'
import type { Condition } from './rule.ts'

const izmir: Condition = { type: 'city', cities: ['İzmir'] }
const buyer: Condition = { type: 'orders', count: { min: 3 }, within_days: 90 }
const member: Condition = { type: 'membership', days: { min: 731 } }

test('the two readings of an "or" are told apart', () => {
  const groups = [{ conditions: [buyer] }, { conditions: [member] }]
  assert.equal(
    describeReading({ conditions: [izmir], any_of: groups }),
    '[Şehir: İzmir] koşuluna mutlaka uyanlardan, ayrıca şunlardan en az birine uyanlar: [Sipariş: son 90 günde en az 3 kez] veya [Üyelik süresi: en az 731 gün].',
  )
  assert.equal(
    describeReading({ conditions: [], any_of: [{ conditions: [izmir, member] }, { conditions: [buyer] }] }),
    'Şunlardan herhangi birine uyanlar: [Şehir: İzmir ve Üyelik süresi: en az 731 gün] veya [Sipariş: son 90 günde en az 3 kez].',
  )
  assert.equal(
    describeReading({ conditions: [], any_of: [{ conditions: [izmir, buyer] }, { conditions: [member] }] }),
    'Şunlardan herhangi birine uyanlar: [Şehir: İzmir ve Sipariş: son 90 günde en az 3 kez] veya [Üyelik süresi: en az 731 gün].',
    'the shared condition may belong to the first group only',
  )
})

test('another reading is compared with the current one', () => {
  const reading = (total: number) => ({ rule: { conditions: [] }, total, groups: [] })
  assert.equal(compareTotals(reading(1111), reading(110)), 'şu ankinden 1.001 kişi fazla')
  assert.equal(compareTotals(reading(100), reading(110)), 'şu ankinden 10 kişi az')
  assert.equal(compareTotals(reading(110), reading(110)), 'şu ankiyle aynı sayıda kişi')
})
