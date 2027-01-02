import { computed, onScopeDispose, ref, shallowRef } from 'vue'

import type { Alternative } from '../api/content.ts'
import type { StoredInstruction } from '../campaign/campaign.ts'
import type { Rule } from '../segment/rule.ts'
import type { FieldName, Text } from './content.ts'
import { planRewrite } from './planRewrite.ts'
import { createTextDraft, type SharedTask, type TextDraft } from './textDraft.ts'
import type { Angle, Variant } from './variants.ts'

/**
 * Holds the texts of a campaign, one for each language that its customers
 * need. An A/B test adds text B in each of these languages.
 */
export function useTexts(findCampaignId: () => string | undefined = () => undefined) {
  const drafts = shallowRef<TextDraft[]>([])
  const language = ref('')
  const variant = ref<Variant>('a')
  /** The angle of text B, empty without an A/B test. */
  const angle = ref<Angle | ''>('')
  /** Why the model has refused the whole campaign, empty otherwise. */
  const refusal = ref('')
  /** What every new text has to follow besides the brief, each only within its scope. */
  const instructions = shallowRef<StoredInstruction[]>([])
  let shared: SharedTask | undefined
  /** Texts of languages that were taken away. Writing them again would cost another call to the model. */
  let setAside: Text[] = []

  const states = computed(() => drafts.value.map((draft) => draft.state))
  /** The text on the screen. */
  const current = computed(() => {
    const sameVariant = states.value.filter((state) => state.variant === variant.value)
    return sameVariant.find((state) => state.language === language.value) ?? sameVariant[0]
  })
  const writing = computed(() => states.value.some((state) => state.phase === 'writing'))
  const finished = computed(() => states.value.filter((state) => state.phase === 'editing'))

  function select(chosen: { language?: string; variant?: Variant }) {
    language.value = chosen.language ?? language.value
    variant.value = chosen.variant ?? variant.value
  }

  /** A copy of the finished texts, as a campaign saves them. */
  function copyTexts(): Text[] {
    return finished.value.map(({ language, variant, content, writtenFor, edited, recheck }) => ({
      language, variant, ...content, written_for: writtenFor, edited, recheck,
    }))
  }

  function clear() {
    drafts.value.forEach((draft) => draft.stop())
    drafts.value = []
    select({ language: '', variant: 'a' })
    angle.value = ''
    refusal.value = ''
    setAside = []
    instructions.value = []
    shared = undefined
  }

  /**
   * Writes text A in every language. They are written at the same time, and
   * one that fails does not stop the others.
   */
  async function writeAll(task: SharedTask, languages: string[]): Promise<void> {
    clear()
    shared = task
    instructions.value = task.instructions
    plan(languages)
    await Promise.all(languages.map((language) => write(language, 'a')))
  }

  /** Writes everything again that planRewrite allows. */
  async function rewriteAll(needed: string[]): Promise<void> {
    const chosen = planRewrite(states.value, needed).texts
    const isChosen = (language: string, variant: Variant) =>
      chosen.some((state) => state.language === language && state.variant === variant)
    await Promise.all(
      plannedLanguages().map((language) => {
        if (isChosen(language, 'a')) return write(language, 'a') // Takes text B along.
        return isChosen(language, 'b') ? write(language, 'b') : undefined
      }),
    )
  }

  /**
   * Writes one text. Text B has to differ from text A, so a new text A means a
   * new text B, unless the marketer has edited that one.
   */
  async function write(language: string, variant: Variant): Promise<void> {
    if (variant === 'a') {
      const first = find(language, 'a')
      if (first === undefined || !(await ask(first))) {
        return
      }
    }
    const second = find(language, 'b')
    if (findOriginal(language) === undefined || second === undefined) {
      return
    }
    if (variant === 'a' && second.state.edited) {
      second.askForRecheck()
    } else {
      await ask(second)
    }
  }

  /**
   * A text that the model refuses takes all others with it: a brief is not
   * harmless only because it was written in another language.
   */
  async function ask(draft: TextDraft): Promise<boolean> {
    const written = await draft.write(findCampaignId())
    if (draft.state.declined) {
      clear()
      refusal.value = draft.state.error
    }
    return written
  }

  /** Starts an A/B test. */
  async function addVariant(chosen: Angle, needed: string[]): Promise<void> {
    angle.value = chosen
    forgetVariant()
    plan(plannedLanguages())
    select({ variant: 'b' })
    await Promise.all(needed.map((language) => write(language, 'b')))
  }

  /** Ends the A/B test and throws text B away in every language. */
  function removeVariant() {
    angle.value = ''
    forgetVariant()
    plan(plannedLanguages())
    select({ variant: 'a' })
  }

  /** A text B belongs to the angle that it was written for. */
  function forgetVariant() {
    setAside = setAside.filter((text) => text.variant === 'a')
  }

  /** Shows the texts of a saved campaign, and what its customers need besides them. */
  async function restore(task: SharedTask, saved: { texts: Text[]; angle: Angle | '' }, languages: string[]): Promise<void> {
    clear()
    shared = task
    instructions.value = task.instructions
    angle.value = saved.angle
    plan([...new Set([...saved.texts.map((text) => text.language), ...languages])])
    await restoreTexts(saved.texts)
  }

  /** Text A first, because text B is checked against it. */
  async function restoreTexts(texts: Text[]): Promise<void> {
    const inOrder = [...texts].sort((one, other) => one.variant.localeCompare(other.variant))
    await Promise.all(inOrder.map((text) => find(text.language, text.variant)?.restore(text)))
  }

  /** Another audience may need other languages. Finished texts are never thrown away. */
  async function changeRule(rule: Rule, languages: string[]): Promise<void> {
    if (shared === undefined) {
      return
    }
    shared = { ...shared, rule }
    plan([...new Set([...finished.value.map((state) => state.language), ...languages])])
    await Promise.all(drafts.value.map((draft) => draft.changeTask({ rule })))
  }

  /** Nothing is written for a new language yet, but one that comes back brings its texts along. */
  async function changeLanguages(chosen: string[], needed: string[]): Promise<void> {
    if (shared === undefined) {
      return
    }
    shared = { ...shared, languages: chosen }
    const known = [...setAside, ...copyTexts()]
    const returning = setAside.filter((text) => chosen.includes(text.language))
    setAside = known.filter((text) => !chosen.includes(text.language))
    const kept = [...plannedLanguages(), ...returning.map((text) => text.language)].filter((language) => chosen.includes(language))
    plan([...new Set([...kept, ...needed])])
    await Promise.all([
      ...drafts.value.map((draft) => draft.changeTask({ languages: chosen })),
      restoreTexts(returning),
    ])
  }

  /** The texts stay, but their reviews may change: a discount from the instruction is an invented one now. */
  async function removeInstruction(removed: StoredInstruction): Promise<void> {
    if (shared === undefined) {
      return
    }
    instructions.value = instructions.value.filter((instruction) => instruction !== removed)
    const changed = { instructions: instructions.value }
    shared = { ...shared, ...changed }
    await Promise.all(drafts.value.map((draft) => draft.changeTask(changed)))
  }

  /** Without its review a text cannot be approved. */
  async function checkAgain(): Promise<void> {
    await Promise.all(drafts.value.map((draft) => draft.checkAgain()))
  }

  function plannedLanguages(): string[] {
    return [...new Set(states.value.map((state) => state.language))]
  }

  /** Makes room for exactly these languages, in an A/B test for both texts. */
  function plan(languages: string[]) {
    const task = shared
    if (task === undefined) {
      return
    }
    const before = drafts.value
    const variants: Variant[] = angle.value === '' ? ['a'] : ['a', 'b']
    drafts.value = variants.flatMap((variant) =>
      languages.map((language) => find(language, variant) ?? createTextDraft(language, variant, task, () => (variant === 'b' ? findOriginal(language) : undefined))),
    )
    before.filter((draft) => !drafts.value.includes(draft)).forEach((draft) => draft.stop())
  }

  function edit(field: FieldName, text: string) {
    if (!current.value) {
      return
    }
    const { language, variant } = current.value
    find(language, variant)?.edit(field, text)
    if (variant === 'a' && field === 'email_subject') {
      find(language, 'b')?.checkSoon() // Its warning compares the two subjects.
    }
  }

  /** The text on the screen is right for the audience of now. */
  function confirm() {
    if (current.value) {
      find(current.value.language, current.value.variant)?.confirm()
    }
  }

  /** What text B in this language has to differ from, undefined without an A/B test or a finished text A. */
  function findOriginal(language: string): Alternative | undefined {
    const original = find(language, 'a')?.state
    return angle.value !== '' && original?.phase === 'editing' ? { angle: angle.value, original: { ...original.content } } : undefined
  }

  function find(language: string, variant: Variant): TextDraft | undefined {
    return drafts.value.find(({ state }) => state.language === language && state.variant === variant)
  }

  onScopeDispose(clear)

  return {
    states, current, writing, finished, refusal, angle, instructions,
    select, copyTexts, writeAll, rewriteAll, write, addVariant, removeVariant, restore, changeRule, changeLanguages, removeInstruction, checkAgain, edit, confirm, clear,
  }
}
