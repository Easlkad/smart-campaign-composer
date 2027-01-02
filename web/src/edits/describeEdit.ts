import { fieldLabels } from '../content/content.ts'
import { describeProblem } from '../content/describeProblem.ts'
import { nameText } from '../content/nameText.ts'
import { nameLanguage } from '../segment/languages.ts'
import type { StoredInstruction } from '../campaign/campaign.ts'
import type { EditProposal, EditScope } from './edits.ts'

const reasons: Record<string, string> = {
  unknown_value: 'Böyle bir şehir veya kategori yok.',
  not_selectable: 'Kitle bu bilgiyle seçilemiyor.',
  language_not_available: 'Bu dilde kampanya yazılamıyor.',
  out_of_scope: 'Seçtiğiniz metinlerin dışında kalıyor.',
  not_editable: 'Bu, talimatla yapılamaz. Sayfadaki düğmeleri kullanın.',
  instruction: 'Bu kampanyayla ilgili değil.',
}

export function describeReason(reason: string): string {
  return reasons[reason] ?? 'Bu kısım yapılamadı.'
}

const channelNames = { sms: 'SMS', email: 'email' }

/** Names the texts that an edit was limited to, empty when it was not. */
export function describeScope(scope: EditScope | null): string {
  return [
    scope?.languages?.map(nameLanguage),
    scope?.channels?.map((channel) => channelNames[channel]),
    scope?.variants?.map((variant) => `${variant.toUpperCase()} metni`),
  ].filter((names) => names !== undefined).map((names) => names.join(' ve ')).join(', ')
}

/** What the proposal adds to the instructions that later texts follow as well. */
export function listNewInstructions({ draft }: EditProposal, known: StoredInstruction[] = []): string[] {
  const key = (instruction: StoredInstruction) => JSON.stringify([instruction.text, instruction.scope])
  const old = known.map(key)
  return (draft.instructions ?? []).filter((instruction) => !old.includes(key(instruction))).map(({ text }) => text)
}

/** What the marketer has to look at in the new texts. */
export function listRemarks({ checks, draft }: EditProposal): { text: string; serious: boolean }[] {
  return checks.flatMap(({ language, variant, draft: { problems, warnings } }) =>
    [...problems, ...warnings].map((problem) => ({
      text: `${nameText(language, variant, draft.angle_b !== '')}, ${fieldLabels[problem.path]}: ${describeProblem(problem)}`,
      serious: problems.includes(problem),
    })),
  )
}

/** Names the texts that were written for the old audience. */
export function nameOutdated({ outdated, draft }: EditProposal): string {
  return outdated.map((key) => {
    const [language = '', variant = ''] = key.split('.')
    return nameText(language, variant, draft.angle_b !== '')
  }).join(', ')
}
