import { ApiError } from './http.ts'

const messages: Record<string, string> = {
  invalid_brief: 'Brief 1 ile 2.000 karakter arasında olmalı.',
  brief_refused: 'Yapay zekâ bu brief’i işlemeyi reddetti. Brief’i değiştirip yeniden deneyin.',
  unusable_answer: 'Yapay zekâ geçerli bir sonuç üretemedi. Yeniden deneyin veya brief’i sadeleştirin.',
  llm_unavailable: 'Yapay zekâ servisine ulaşılamıyor. Biraz sonra yeniden deneyin.',
  unreachable: 'Sunucuya ulaşılamıyor. Bağlantınızı kontrol edip yeniden deneyin.',
  interrupted: 'Bağlantı yarıda kesildi. Yeniden deneyin.',
}

export function errorMessage(error: unknown): string {
  const known = error instanceof ApiError ? messages[error.code] : undefined
  return known ?? 'Beklenmeyen bir hata oluştu. Yeniden deneyin.'
}
