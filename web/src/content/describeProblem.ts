import type { Problem } from './content.ts'

/** A warning never stops a text, and neither does one that is newer than this page. */
export function describeWarning(warning: Problem): string {
  return describeProblem(warning, 'Göndermeden önce bu alanı gözden geçirin.')
}

/** Explains a problem or a warning. The codes come from the backend. */
export function describeProblem({ code, value }: Problem, unknown = 'Bu metin gönderilemez.'): string {
  switch (code) {
    case 'empty':
      return 'Bu alan boş bırakılamaz.'
    case 'too_long':
      return `${value} karakter fazla. En uzun isimli müşteride de sınırı aşmamalı.`
    case 'line_break':
      return 'Tek satır olmalı.'
    case 'unknown_variable':
      return `{{${value}}} diye bir değişken yok.`
    case 'broken_variable':
      return 'Bir değişkenin süslü parantezi eksik. Doğrusu: {{first_name}}'
    case 'invented_discount':
      return `Brief’te %${value} geçmiyor. Doğru olduğundan emin olun.`
    case 'untrusted_link':
      return `“${value}” izin verilen bir adrese gitmiyor. Düzeltin veya silin. Link değilse noktadan sonra boşluk bırakın.`
    case 'insecure_link':
      return `“${value}” https:// ile başlamalı.`
    case 'link_variable':
      return `“${value}” müşteri bilgisi taşıyor. Linkin içinde değişken kullanılamaz.`
    case 'invented_link':
      return `Brief’te “${value}” geçmiyor. Sayfanın doğru olduğundan emin olun.`
    case 'similar_to_a':
      return `Konu A’nınkine çok benziyor (ortak kelimeler: %${value}). Test iki metnin farkını ölçemeyebilir.`
    default:
      return unknown
  }
}
