/** Text A, or the second text of an A/B test. Without a test every text is A. */
export type Variant = 'a' | 'b'

/** The reason that text B gives the customer to react, the same in every language. */
export type Angle = 'benefit' | 'curiosity' | 'urgency' | 'reminder'

export const angles: { value: Angle; name: string; explanation: string; example: string }[] = [
  {
    value: 'benefit', name: 'Fayda', explanation: 'Müşterinin ne kazanacağıyla başlar.',
    example: 'Sepetindeki ürünleri şimdi %10 daha ucuza al.',
  },
  {
    value: 'curiosity', name: 'Merak', explanation: 'Bir soru veya ipucuyla başlar.',
    example: 'Sepetinde seni bekleyen bir sürpriz var, gördün mü?',
  },
  {
    value: 'urgency', name: 'Aciliyet', explanation: 'Neden şimdi davranmak gerektiğini söyler. Brief’te olmayan bir son tarih eklenmez.',
    example: '%10 indirimin hazır, alışverişini erteleme.',
  },
  {
    value: 'reminder', name: 'Hatırlatma', explanation: 'Unutulmuş olabilecek bir şeyi akla getirir.',
    example: 'Sepetinde bir şey unuttun, senin için duruyor.',
  },
]

export function nameAngle(angle: Angle): string {
  return angles.find(({ value }) => value === angle)?.name ?? angle
}

/** How many customers each text reaches. */
export interface VariantCount {
  people: number
  sms: number
  email: number
}

export type VariantCounts = Record<Variant, VariantCount>
