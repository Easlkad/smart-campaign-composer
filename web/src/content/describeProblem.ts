import type { Problem } from './content.ts'

/** Explains a problem or a warning. The codes come from the backend. */
export function describeProblem({ code, value }: Problem): string {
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
    default:
      return 'Bu metin gönderilemez.'
  }
}
