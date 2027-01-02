import { reactive } from 'vue'

import { checkContent, composeContent, type Alternative, type TextTask } from '../api/content.ts'
import { errorMessage } from '../api/errorMessage.ts'
import { ApiError } from '../api/http.ts'
import type { Rule } from '../segment/rule.ts'
import type { Content, ContentDraft, ContentProgress, FieldName, FieldSize, Preview, Text } from './content.ts'
import type { Variant } from './variants.ts'

const checkDelayMs = 300

/** The content in one language, while it is written, edited and checked. */
export interface TextState {
  readonly language: string
  readonly variant: Variant
  /** Empty also means that writing has failed, see the error. */
  phase: 'empty' | 'writing' | 'editing'
  content: Content
  sizes: Partial<Record<FieldName, FieldSize>>
  /** The backend's review of the current content, undefined until it arrives. */
  review?: ContentDraft
  /** Stays on the screen while an edited text is being checked. */
  previews: Preview[]
  error: string
  /** Whether the model has refused to write this text. */
  declined: boolean
  /** Whether the marketer has changed the content of the model. */
  edited: boolean
  /** The rule that the content was written for, or that the marketer has checked it against. */
  writtenFor: Rule
  /** Whether that is another rule than the one of now. */
  outdated: boolean
  /** Whether text A was written again after the marketer had edited this text B. */
  recheck: boolean
}

export type TextDraft = ReturnType<typeof createTextDraft>

/** What all texts of a campaign have in common. */
export type SharedTask = Omit<TextTask, 'language' | 'variant'>

/** Text B is written and checked against the text A of that moment. Text A has nothing to differ from. */
export function createTextDraft(language: string, variant: Variant, shared: SharedTask, findOriginal: () => Alternative | undefined) {
  const state: TextState = reactive({ language, variant, writtenFor: shared.rule, ...emptyState() })
  let task: TextTask = { ...shared, language, variant }
  // Only the newest request may change the state.
  let request = new AbortController()
  let checkTimer: ReturnType<typeof setTimeout> | undefined

  function startRequest(): AbortSignal {
    stop()
    request = new AbortController()
    return request.signal
  }

  function stop() {
    clearTimeout(checkTimer)
    request.abort()
  }

  /** Returns whether there is a new text. If not, the one of before stays. */
  async function write(campaignId?: string): Promise<boolean> {
    const before = state.phase === 'editing' ? { ...state } : emptyState()
    const signal = startRequest()
    Object.assign(state, emptyState(), { phase: 'writing' })
    try {
      const draft = await composeContent({ ...task, alternative: findOriginal(), campaign_id: campaignId }, (progress) => {
        if (!signal.aborted) {
          addProgress(progress)
        }
      }, signal)
      if (!signal.aborted) {
        state.content = draft.content
        state.writtenFor = task.rule
        state.phase = 'editing'
        showReview(draft)
        return true
      }
    } catch (reason) {
      if (!signal.aborted) {
        // Half a text looks finished, so nothing of it is kept.
        Object.assign(state, before, {
          error: errorMessage(reason),
          declined: reason instanceof ApiError && reason.code === 'brief_refused',
        })
      }
    }
    return false
  }

  /** Shows the content of a saved campaign. */
  function restore({ written_for, edited, recheck, sms, email_subject, email_body }: Text): Promise<void> {
    Object.assign(state, emptyState(), {
      content: { sms, email_subject, email_body }, writtenFor: written_for ?? task.rule, edited, recheck, phase: 'editing',
    })
    return check(startRequest())
  }

  function addProgress({ field, text, length, limit }: ContentProgress) {
    state.content[field] += text
    state.sizes[field] = { length, limit }
  }

  function edit(field: FieldName, text: string) {
    state.content[field] = text
    state.edited = true
    checkSoon()
  }

  /** Waits for the next key before it asks for a review. */
  function checkSoon() {
    if (state.phase === 'editing') {
      state.review = undefined
      const signal = startRequest()
      checkTimer = setTimeout(() => check(signal), checkDelayMs)
    }
  }

  /** Keeps the content for an edited campaign and checks it with its customers. */
  async function changeTask(changed: Partial<SharedTask>): Promise<void> {
    task = { ...task, ...changed }
    if (state.phase === 'editing') {
      state.review = undefined
      await check(startRequest())
    }
  }

  /** Repeats a check that has failed. */
  async function checkAgain(): Promise<void> {
    if (state.phase === 'editing' && state.review === undefined) {
      await check(startRequest())
    }
  }

  /** The marketer has read the content and finds it right for the rule of now. */
  function confirm() {
    state.writtenFor = task.rule
    state.outdated = false
    state.recheck = false
  }

  /** What this text B has to differ from is a new text now. */
  function askForRecheck() {
    state.recheck = true
    checkSoon()
  }

  async function check(signal: AbortSignal) {
    state.error = ''
    try {
      const draft = await checkContent({ ...task, alternative: findOriginal() }, state.content, state.writtenFor, signal)
      if (!signal.aborted) {
        showReview(draft)
      }
    } catch (reason) {
      if (!signal.aborted) {
        state.error = errorMessage(reason)
      }
    }
  }

  function showReview(draft: ContentDraft) {
    state.review = draft
    state.sizes = draft.sizes
    state.previews = draft.previews
    state.outdated = draft.outdated
  }

  return { state, write, restore, edit, checkSoon, changeTask, checkAgain, confirm, askForRecheck, stop }
}

/** Whether the marketer has to read a text again before the approval. */
export function needsCheck({ outdated, recheck }: TextState): boolean {
  return outdated || recheck
}

function emptyState(): Omit<TextState, 'language' | 'variant' | 'writtenFor'> {
  return {
    phase: 'empty',
    content: { sms: '', email_subject: '', email_body: '' },
    sizes: {},
    review: undefined,
    previews: [],
    error: '',
    declined: false,
    edited: false,
    outdated: false,
    recheck: false,
  }
}
