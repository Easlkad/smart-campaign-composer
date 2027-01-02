import { nameLanguage } from '../segment/languages.ts'

/** With an A/B test the texts of a language are told apart by their letter. */
export function nameText(language: string, variant: string, testing: boolean): string {
  return nameLanguage(language) + (testing ? ` ${variant.toUpperCase()}` : '')
}
