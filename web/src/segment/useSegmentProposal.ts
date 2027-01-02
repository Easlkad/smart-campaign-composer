import { ref, shallowRef } from 'vue'

import { errorMessage } from '../api/errorMessage.ts'
import { composeSegment, countAudience, editSegment, type SegmentProposal } from '../api/segments.ts'
import type { Draft, Origin } from '../campaign/campaign.ts'
import { assignLanguages } from './languages.ts'
import type { Rule } from './rule.ts'

/** Holds the segment of the last brief and how its request is going. */
export function useSegmentProposal() {
  /** The brief that the proposal belongs to. */
  const brief = ref('')
  const proposal = shallowRef<SegmentProposal>()
  const loading = ref(false)
  const error = ref('')
  /** Whether the marketer is changing the rule by hand. */
  const editing = ref(false)
  const applying = ref(false)
  const editError = ref('')

  function compose(newBrief: string) {
    return show(newBrief, () => composeSegment(newBrief))
  }

  /** Shows the segment of a saved campaign with its current audience. */
  function restore(saved: Origin & Draft) {
    return show(saved.brief, () => propose(saved))
  }

  /** Shows another rule of the same campaign. The old one stays until the new audience is counted. */
  async function replace(saved: Origin & Draft) {
    try {
      proposal.value = await propose(saved)
      stopEditing()
    } catch (reason) {
      clearProposal()
      error.value = errorMessage(reason)
    }
  }

  async function propose({ language, rule, unsupported, languages }: Origin & Draft): Promise<SegmentProposal> {
    return { language, rule, unsupported, languages, audience: assignLanguages(await countAudience(rule, language), languages, language) }
  }

  function chooseLanguages(languages: string[]) {
    if (proposal.value) {
      const { audience, language } = proposal.value
      proposal.value = { ...proposal.value, languages, audience: assignLanguages(audience, languages, language) }
    }
  }

  function clear() {
    brief.value = ''
    clearProposal()
  }

  function clearProposal() {
    proposal.value = undefined
    error.value = ''
    stopEditing()
  }

  function startEditing() {
    editing.value = true
  }

  function stopEditing() {
    editing.value = false
    applying.value = false
    editError.value = ''
  }

  /** Returns whether the edited rule has replaced the old one. */
  async function applyRule(rule: Rule): Promise<boolean> {
    const before = proposal.value
    if (before === undefined) {
      return false
    }
    applying.value = true
    editError.value = ''
    try {
      const edited = await editSegment(rule, before)
      if (proposal.value !== before) {
        return false // Another brief was sent in the meantime.
      }
      const { languages, language } = before
      proposal.value = { ...edited, languages, audience: assignLanguages(edited.audience, languages, language) }
      stopEditing()
      return true
    } catch (reason) {
      if (proposal.value === before) {
        editError.value = errorMessage(reason)
        applying.value = false
      }
      return false
    }
  }

  async function show(newBrief: string, load: () => Promise<SegmentProposal>) {
    // An old segment next to a new brief could be approved by mistake.
    clear()
    brief.value = newBrief
    loading.value = true
    try {
      proposal.value = await load()
    } catch (reason) {
      error.value = errorMessage(reason)
    } finally {
      loading.value = false
    }
  }

  return {
    brief, proposal, loading, error, compose, restore, replace, chooseLanguages, clear,
    editing, applying, editError, startEditing, stopEditing, applyRule,
  }
}
