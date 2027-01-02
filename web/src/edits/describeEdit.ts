import { fieldLabels } from '../content/content.ts'
import { describeProblem, describeWarning } from '../content/describeProblem.ts'
import { nameText } from '../content/nameText.ts'
import { formatNumber } from '../format.ts'
import { nameLanguage } from '../segment/languages.ts'
import type { EditProposal, EditScope } from './edits.ts'

const reasons: Record<string, string> = {
  unknown_value: 'Böyle bir şehir veya kategori yok.',
  not_selectable: 'Kitle bu bilgiyle seçilemiyor.',
  language_not_available: 'Bu dilde kampanya yazılamıyor.',
  out_of_scope: 'Seçtiğiniz metinlerin dışında kalıyor.',
  not_editable: 'Bu, talimatla yapılamaz. Sayfadaki düğmeleri kullanın.',
  instruction: 'Bu kampanyayla ilgili değil.',
  no_change: 'Zaten böyle, değişecek bir şey çıkmadı.',
  no_readers: 'Bu kitlede bu metinleri alacak, izni olan kimse yok. Bu yüzden yazdırılmadı.',
  not_understood: 'Yapay zekâ bu kısmı anlamadı. Başka kelimelerle yeniden isteyin.',
}

export function describeReason(reason: string): string {
  return reasons[reason] ?? 'Bu kısım yapılamadı.'
}

const channelNames = { sms: 'SMS', email: 'email' }

/** Names the texts that an edit was limited to, empty when it was not. Without an A/B test nobody knows a text A. */
export function describeScope(scope: EditScope | null, testing: boolean): string {
  return [
    scope?.languages?.map(nameLanguage),
    testing ? scope?.variants?.map((variant) => `${variant.toUpperCase()} metni`) : undefined,
    scope?.channels?.map((channel) => channelNames[channel]),
  ].filter((names) => names !== undefined).map((names) => names.join(' ve ')).join(', ')
}

/** Says how long every new SMS is. The number of parts comes from the customers of the preview. */
export function describeSmsSizes({ checks, draft, scope }: EditProposal): { text: string }[] {
  if (scope?.channels && !scope.channels.includes('sms')) {
    return []
  }
  return checks.map(({ language, variant, draft: { sizes, sms_size } }) => ({
    text: `${checks.length > 1 ? `${nameText(language, variant, draft.angle_b !== '')}, ` : ''}SMS: en fazla ${formatNumber(sizes.sms.length)} / ${formatNumber(sizes.sms.limit)} karakter, örnek müşterilerde kişi başına ${sms_size.parts} SMS`,
  }))
}

/** What the marketer has to look at in the new texts. */
export function listRemarks({ checks, draft }: EditProposal): { text: string; serious: boolean }[] {
  return checks.flatMap(({ language, variant, draft: { problems, warnings } }) =>
    [...problems, ...warnings].map((problem) => {
      const serious = problems.includes(problem)
      const description = serious ? describeProblem(problem) : describeWarning(problem)
      return { text: `${nameText(language, variant, draft.angle_b !== '')}, ${fieldLabels[problem.path]}: ${description}`, serious }
    }),
  )
}

/** Names the texts that were written for the old audience. */
export function nameOutdated({ outdated, draft }: EditProposal): string {
  return outdated.map((key) => {
    const [language = '', variant = ''] = key.split('.')
    return nameText(language, variant, draft.angle_b !== '')
  }).join(', ')
}
