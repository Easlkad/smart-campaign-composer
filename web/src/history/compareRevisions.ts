import type { Draft } from '../campaign/campaign.ts'
import { fieldLabels, type FieldName, type Text } from '../content/content.ts'
import { nameText } from '../content/nameText.ts'
import { nameAngle } from '../content/variants.ts'
import { describeRule } from '../segment/describeRule.ts'
import { describeScope } from '../edits/describeEdit.ts'
import { nameLanguage } from '../segment/languages.ts'
import { compareTexts, type Comparison } from './compareTexts.ts'

/** One part of a campaign that is different in two versions. */
export interface Difference extends Comparison {
  name: string
  kind: 'changed' | 'added' | 'removed'
}

export interface RevisionComparison {
  differences: Difference[]
  /** The names of the parts that are the same. */
  unchanged: string[]
}

/** A part as a person reads it, undefined where a version does not have it. */
type Part = [name: string, before: string | undefined, after: string | undefined]

const fieldNames = Object.keys(fieldLabels) as FieldName[]

/** Compares what the customers would get, and who. */
export function compareRevisions(before: Draft, after: Draft): RevisionComparison {
  const comparison: RevisionComparison = { differences: [], unchanged: [] }
  for (const [name, old, now] of listParts(before, after)) {
    if (old === undefined && now === undefined) continue
    const texts = compareTexts(old ?? '', now ?? '')
    const kind = old === undefined ? 'added' : now === undefined ? 'removed' : 'changed'
    const same = kind === 'changed' && [...texts.before, ...texts.after].every(({ changed }) => !changed)
    if (same) comparison.unchanged.push(name)
    else comparison.differences.push({ name, kind, ...texts })
  }
  return comparison
}

/** Lists everything that a version has, in the words of the comparison. */
export function describeRevision(revision: Draft): { name: string; text: string }[] {
  return listParts(revision, revision).flatMap(([name, text]) => (text === undefined ? [] : { name, text }))
}

function listParts(before: Draft, after: Draft): Part[] {
  const testing = before.angle_b !== '' || after.angle_b !== ''
  return [
    ['Hedef kitle', describeRule(before.rule), describeRule(after.rule)],
    ['Mesaj dilleri', nameLanguages(before.languages), nameLanguages(alignLanguages(after.languages, before.languages))],
    ['B metninin yaklaşımı', describeAngle(before), describeAngle(after)],
    ...listTexts(before, after).flatMap(({ language, variant }) => {
      const name = nameText(language, variant, testing)
      const [old, now] = [before, after].map(({ texts }) => findText(texts, language, variant))
      return fieldNames.map((field): Part => [`${name}, ${fieldLabels[field]}`, old?.[field], now?.[field]])
    }),
    ['Sonraki yazımlar için talimatlar', listInstructions(before, testing), listInstructions(after, testing)],
  ]
}

function listInstructions({ instructions = [] }: Draft, testing: boolean): string | undefined {
  const lines = instructions.map(({ text, scope }) => (scope ? `${text} (yalnızca ${describeScope(scope, testing)})` : text))
  return lines.length > 0 ? lines.join('\n') : undefined
}

function nameLanguages(languages: string[]): string {
  return languages.map(nameLanguage).join(', ')
}

/** A language that was taken away and chosen again stands last, but the order means nothing. */
function alignLanguages(languages: string[], before: string[]): string[] {
  return [...before.filter((language) => languages.includes(language)), ...languages.filter((language) => !before.includes(language))]
}

function describeAngle({ angle_b }: Draft): string | undefined {
  return angle_b === '' ? undefined : nameAngle(angle_b)
}

/** The texts that at least one of the versions has, in the order of the newer one. */
function listTexts(before: Draft, after: Draft): Text[] {
  const gone = before.texts.filter(({ language, variant }) => !findText(after.texts, language, variant))
  return [...after.texts, ...gone]
}

function findText(texts: Text[], language: string, variant: string): Text | undefined {
  return texts.find((text) => text.language === language && text.variant === variant)
}
