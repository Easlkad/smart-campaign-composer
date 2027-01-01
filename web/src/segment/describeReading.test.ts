import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeReading } from './describeReading.ts'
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
})
