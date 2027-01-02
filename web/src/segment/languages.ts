import type { Audience, LanguageAudience } from './rule.ts'

const names = new Intl.DisplayNames('tr', { type: 'language' })

export function nameLanguage(code: string): string {
  return code === '' ? 'Dili bilinmeyen' : (names.of(code) ?? code)
}

/** The languages that the recipients need a text in, the main one first. */
export function planLanguages(audience: Audience, mainLanguage: string): string[] {
  const needed = new Set(findRecipients(audience).map((group) => group.text_language))
  return [...needed].sort((a, b) => Number(b === mainLanguage) - Number(a === mainLanguage))
}

/** Without a text in their language, people get the one in the main language. */
export function assignLanguages(audience: Audience, chosen: string[], mainLanguage: string): Audience {
  const languages = audience.languages.map((group) => ({
    ...group, text_language: chosen.includes(group.language) ? group.language : mainLanguage,
  }))
  return { ...audience, languages }
}

/** Languages that nobody in the old audience could be written to in, and that have not been chosen. */
export function findNewLanguages(before: Audience, after: Audience, chosen: string[]): LanguageAudience[] {
  const known = [...findRecipients(before).map((group) => group.language), ...chosen]
  return findRecipients(after).filter((group) => group.available && !known.includes(group.language))
}

export interface RecipientGroup extends LanguageAudience {
  /** The language of the text that they get, undefined while it is missing. */
  gets?: string
}

/**
 * Says which text every group of recipients gets. Without a text in their
 * language they get the main one, if the marketer has accepted that.
 */
export function assignTexts(
  audience: Audience, mainLanguage: string, available: string[], accepted: string[],
): RecipientGroup[] {
  return findRecipients(audience).map((group) => {
    const wanted = accepted.includes(group.text_language) && !available.includes(group.text_language)
      ? mainLanguage
      : group.text_language
    return { ...group, gets: available.includes(wanted) ? wanted : undefined }
  })
}

/**
 * The languages in which an A/B test lacks the text B for somebody. People
 * without a text in their language get the main one, so that needs its text B, too.
 */
export function findMissingVariants(audience: Audience, mainLanguage: string, withA: string[], withB: string[]): string[] {
  const sent = findRecipients(audience).map(({ language }) => (withA.includes(language) ? language : mainLanguage))
  return withA.filter((language) => sent.includes(language) && !withB.includes(language))
}

function findRecipients(audience: Audience): LanguageAudience[] {
  return audience.languages.filter((group) => group.sms + group.email > 0)
}
