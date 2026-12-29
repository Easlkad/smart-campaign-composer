import { onScopeDispose, ref, shallowRef } from 'vue'

import { checkContent, composeContent, type Campaign } from '../api/content.ts'
import { errorMessage } from '../api/errorMessage.ts'
import type { Rule } from '../segment/rule.ts'
import type { Content, ContentDraft, ContentProgress, FieldName, FieldSize, Preview } from './content.ts'

const checkDelayMs = 300

type Phase = 'empty' | 'writing' | 'editing'

/** Holds the texts of a campaign while they are written, edited and checked. */
export function useContentDraft() {
  const phase = ref<Phase>('empty')
  const texts = ref<Content>(emptyContent())
  const sizes = ref<Partial<Record<FieldName, FieldSize>>>({})
  /** The backend's review of the current texts, undefined until it arrives. */
  const review = shallowRef<ContentDraft>()
  /** Stays on the screen while an edited text is being checked. */
  const previews = shallowRef<Preview[]>([])
  const error = ref('')
  /** Whether the marketer has changed the texts of the model. */
  const edited = ref(false)
  /** Whether the segment has changed since the texts were written. */
  const forOldRule = ref(false)

  let campaign: Campaign | undefined
  // Only the newest request may change the state.
  let request = new AbortController()
  let checkTimer: ReturnType<typeof setTimeout> | undefined

  function startRequest(): AbortSignal {
    stopRequest()
    request = new AbortController()
    return request.signal
  }

  function stopRequest() {
    clearTimeout(checkTimer)
    request.abort()
  }

  function clear() {
    stopRequest()
    phase.value = 'empty'
    texts.value = emptyContent()
    sizes.value = {}
    review.value = undefined
    previews.value = []
    error.value = ''
    edited.value = false
    forOldRule.value = false
  }

  /** Returns whether the texts are complete. */
  async function write(newCampaign: Campaign): Promise<boolean> {
    clear()
    campaign = newCampaign
    phase.value = 'writing'
    const signal = startRequest()
    try {
      const draft = await composeContent(campaign, (progress) => {
        if (!signal.aborted) {
          addProgress(progress)
        }
      }, signal)
      if (signal.aborted) {
        return false
      }
      texts.value = draft.content
      showReview(draft)
      phase.value = 'editing'
      return true
    } catch (reason) {
      if (!signal.aborted) {
        // Half a text looks finished, so nothing of it is kept.
        clear()
        error.value = errorMessage(reason)
      }
      return false
    }
  }

  /** Shows the texts of a saved campaign. */
  function restore(savedCampaign: Campaign, content: Content) {
    clear()
    campaign = savedCampaign
    texts.value = { ...content }
    phase.value = 'editing'
    return check(startRequest())
  }

  function addProgress({ field, text, length, limit }: ContentProgress) {
    texts.value[field] += text
    sizes.value[field] = { length, limit }
  }

  function edit(field: FieldName, text: string) {
    texts.value[field] = text
    edited.value = true
    review.value = undefined
    const signal = startRequest()
    checkTimer = setTimeout(() => check(signal), checkDelayMs)
  }

  /** Keeps the texts for an edited rule and checks them with its customers. */
  function changeRule(rule: Rule) {
    if (campaign === undefined || phase.value !== 'editing') {
      return
    }
    campaign = { ...campaign, rule }
    forOldRule.value = true
    review.value = undefined
    return check(startRequest())
  }

  async function check(signal: AbortSignal) {
    if (campaign === undefined) {
      return
    }
    error.value = ''
    try {
      const draft = await checkContent(campaign, texts.value, signal)
      if (!signal.aborted) {
        showReview(draft)
      }
    } catch (reason) {
      if (!signal.aborted) {
        error.value = errorMessage(reason)
      }
    }
  }

  function showReview(draft: ContentDraft) {
    review.value = draft
    sizes.value = draft.sizes
    previews.value = draft.previews
  }

  onScopeDispose(stopRequest)

  return { phase, texts, sizes, review, previews, error, edited, forOldRule, write, restore, edit, changeRule, clear }
}

function emptyContent(): Content {
  return { sms: '', email_subject: '', email_body: '' }
}
