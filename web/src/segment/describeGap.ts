import { describeCondition } from './describeCondition.ts'
import { numberedConditions, type Gap, type Rule } from './rule.ts'

const reasons: Record<Gap['reason'], string> = {
  unknown_value: 'Bu değer müşteri verisindeki şehir ve kategoriler arasında yok.',
  not_selectable: 'Müşteriler bu bilgiye göre seçilemiyor.',
  alternative: 'Kural bulunduğunda “veya” ile bağlanan farklı koşullar desteklenmiyordu.',
  instruction: 'Hedef kitleyi tarif etmiyor.',
  message_language: 'Mesaj dili brief’ten seçilmiyor: herkes kendi dilindeki metni, o yoksa ana dildekini alır.',
}

const audienceChanges: Record<Exclude<Gap['effect'], 'unchecked'>, string> = {
  wider: 'Kitle genişledi: bu kısma uymayan kişiler de mesaj alır.',
  narrower: 'Kitle daraldı: tarif ettiğiniz bazı kişiler mesaj almaz.',
  unclear: 'Kitle tarif ettiğinizden farklı olabilir.',
  none: 'Kitleyi değiştirmez.',
}

export interface GapDescription {
  quote: string
  reason: string
  /** What was done instead and who gets the message because of that. */
  effect: string
}

export function describeGap(gap: Gap, rule: Rule): GapDescription {
  return {
    quote: gap.quote,
    reason: reasons[gap.reason],
    effect: describeEffect(gap, rule),
  }
}

function describeEffect(gap: Gap, rule: Rule): string {
  if (gap.effect === 'unchecked') {
    return 'Kuralı elle değiştirdiniz; bu kısmı karşılayıp karşılamadığını kontrol edin.'
  }
  return `${describeReplacement(gap, rule)} ${audienceChanges[gap.effect]}`
}

function describeReplacement(gap: Gap, rule: Rule): string {
  const condition = gap.replaced_by === null ? undefined : numberedConditions(rule)[gap.replaced_by]
  if (condition === undefined) {
    return 'Bu kısım uygulanmadı.'
  }
  const { label, value } = describeCondition(condition)
  return `Yerine daha genel olan “${label}: ${value}” koşulu kullanıldı.`
}
