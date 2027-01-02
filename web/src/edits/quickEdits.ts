import type { TextState } from '../content/textDraft.ts'
import type { Variant } from '../content/variants.ts'
import { nameLanguage } from '../segment/languages.ts'
import type { Channel, EditRequest, EditScope } from './edits.ts'

/** What a button asks for. The api knows no operations, only instructions. */
export const quickEdits: { name: string; instruction: string }[] = [
  { name: 'Kısalt', instruction: 'Kısalt' },
  { name: 'Daha samimi', instruction: 'Daha samimi yaz' },
  { name: 'Daha resmi', instruction: 'Daha resmi yaz' },
  { name: '3 alternatif', instruction: '3 alternatif yaz' },
]

/** One channel of one text. The variant is named even without an A/B test, or a later text B would follow the instruction too. */
export function scopeOf(language: string, variant: Variant, channel: Channel): EditScope {
  return { languages: [language], variants: [variant], channels: [channel] }
}

/** Asks for the texts that a language lacks, each from its counterpart in the main language. Undefined when there is none. */
export function planTranslation(states: TextState[], language: string, mainLanguage: string): EditRequest | undefined {
  const hasOriginal = (variant: Variant) =>
    states.some((state) => state.language === mainLanguage && state.variant === variant && state.phase === 'editing')
  const variants = states
    .filter((state) => state.language === language && state.phase === 'empty' && hasOriginal(state.variant))
    .map((state) => state.variant)
  if (language === mainLanguage || variants.length === 0) {
    return undefined
  }
  return {
    instruction: `${nameLanguage(mainLanguage)} metni ${nameLanguage(language)} diline çevir`,
    scope: { languages: [language], variants },
  }
}
