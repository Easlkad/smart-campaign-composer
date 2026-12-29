import { describeCondition } from './describeCondition.ts'
import type { Gap, Rule } from './rule.ts'

const reasons: Record<Gap['reason'], string> = {
  unknown_value: 'Bu değer müşteri verisindeki şehir ve kategoriler arasında yok.',
  not_selectable: 'Müşteriler bu bilgiye göre seçilemiyor.',
  alternative: '“Veya” ile bağlanan farklı koşullar desteklenmiyor.',
  instruction: 'Hedef kitleyi tarif etmiyor.',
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
    effect: `${describeReplacement(gap, rule)} ${describeEffect(gap)}`,
  }
}

function describeReplacement(gap: Gap, rule: Rule): string {
  const condition = gap.replaced_by === null ? undefined : rule.conditions[gap.replaced_by]
  if (condition === undefined) {
    return 'Bu kısım uygulanmadı.'
  }
  const { label, value } = describeCondition(condition)
  return `Yerine daha genel olan “${label}: ${value}” koşulu kullanıldı.`
}

function describeEffect(gap: Gap): string {
  switch (gap.effect) {
    case 'wider':
      return 'Kitle genişledi: bu kısma uymayan kişiler de mesaj alır.'
    case 'narrower':
      return 'Kitle daraldı: tarif ettiğiniz bazı kişiler mesaj almaz.'
    case 'unclear':
      return 'Kitle tarif ettiğinizden farklı olabilir.'
    case 'none':
      return 'Kitleyi değiştirmez.'
  }
}
