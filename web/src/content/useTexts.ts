import { computed, onScopeDispose, ref, shallowRef } from 'vue'

import type { Rule } from '../segment/rule.ts'
import type { FieldName, Text } from './content.ts'
import { createTextDraft, type SharedTask, type TextDraft } from './textDraft.ts'

/** Holds the texts of a campaign, one for each language that its customers need. */
export function useTexts() {
  const drafts = shallowRef<TextDraft[]>([])
  const selected = ref('')
  let shared: SharedTask | undefined

  const states = computed(() => drafts.value.map((draft) => draft.state))
  /** The text on the screen. */
  const current = computed(() => states.value.find((state) => state.language === selected.value) ?? states.value[0])
  const writing = computed(() => states.value.some((state) => state.phase === 'writing'))
  const finished = computed(() => states.value.filter((state) => state.phase === 'editing'))

  /** A copy of the finished texts, as a campaign saves them. */
  function copyTexts(): Text[] {
    return finished.value.map(({ language, content }) => ({ language, ...content }))
  }

  function clear() {
    drafts.value.forEach((draft) => draft.stop())
    drafts.value = []
    selected.value = ''
    shared = undefined
  }

  /** Writes all texts at the same time. One that fails does not stop the others. */
  async function writeAll(task: SharedTask, languages: string[]): Promise<void> {
    clear()
    shared = task
    plan(languages)
    await Promise.all(drafts.value.map((draft) => draft.write()))
  }

  /** Writes one text that is missing. */
  async function write(language: string): Promise<void> {
    await find(language)?.write()
  }

  /** Shows the texts of a saved campaign, and what its customers need besides them. */
  async function restore(task: SharedTask, texts: Text[], languages: string[]): Promise<void> {
    clear()
    shared = task
    plan([...new Set([...texts.map((text) => text.language), ...languages])])
    await Promise.all(texts.map(({ language, ...content }) => find(language)?.restore(content)))
  }

  /** Another audience may need other languages. Finished texts are never thrown away. */
  async function changeRule(rule: Rule, languages: string[]): Promise<void> {
    if (shared === undefined) {
      return
    }
    shared = { ...shared, rule }
    plan([...new Set([...finished.value.map((state) => state.language), ...languages])])
    await Promise.all(drafts.value.map((draft) => draft.changeRule(rule)))
  }

  /** Makes room for exactly these languages. */
  function plan(languages: string[]) {
    const task = shared
    if (task !== undefined) {
      drafts.value = languages.map((language) => find(language) ?? createTextDraft(language, task))
    }
  }

  function edit(field: FieldName, text: string) {
    if (current.value) {
      find(current.value.language)?.edit(field, text)
    }
  }

  function find(language: string): TextDraft | undefined {
    return drafts.value.find((draft) => draft.state.language === language)
  }

  onScopeDispose(clear)

  return { states, selected, current, writing, finished, copyTexts, writeAll, write, restore, changeRule, edit, clear }
}
