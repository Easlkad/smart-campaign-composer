import { computed, onScopeDispose, ref, shallowRef } from 'vue'

import { proposeEdit } from '../api/edits.ts'
import { editErrorMessage } from '../api/errorMessage.ts'
import type { Campaign } from '../campaign/campaign.ts'
import type { FieldName } from '../content/content.ts'
import type { Variant } from '../content/variants.ts'
import type { EditPlace, EditPlan, EditProgress, EditProposal, EditRequest } from './edits.ts'

/** A piece of text that the model is writing. */
export interface WrittenField {
  alternative: number
  language: string
  variant: Variant
  field: FieldName
  text: string
}

/** Holds what was proposed for an instruction. It never touches the campaign itself. */
export function useEditProposal() {
  const phase = ref<'idle' | 'preparing' | 'ready'>('idle')
  const request = shallowRef<EditRequest>()
  /** It stays after the end, so that the result is shown there as well. */
  const place = ref<EditPlace>('campaign')
  const plan = shallowRef<EditPlan>()
  const written = ref<WrittenField[]>([])
  const proposals = shallowRef<EditProposal[]>([])
  const error = ref('')
  /** While a proposal is open, the campaign must stay what the proposal was made for. */
  const open = computed(() => phase.value !== 'idle')
  // Only the newest request may change the state.
  let running = new AbortController()

  /** The campaign is looked up first. A string says why that was not possible. */
  async function ask(newRequest: EditRequest, findCampaign: () => Promise<Campaign | string>, from: EditPlace = 'campaign'): Promise<void> {
    close()
    place.value = from
    const { signal } = running
    request.value = newRequest
    phase.value = 'preparing'
    try {
      const campaign = await findCampaign()
      if (signal.aborted) return
      if (typeof campaign === 'string') {
        fail(campaign)
        return
      }
      const found = await proposeEdit(campaign, newRequest, {
        onPlan: (newPlan) => { if (!signal.aborted) plan.value = newPlan },
        onProgress: (progress) => { if (!signal.aborted) addProgress(progress) },
      }, signal)
      if (!signal.aborted) {
        proposals.value = found
        phase.value = 'ready'
      }
    } catch (reason) {
      if (!signal.aborted) fail(editErrorMessage(reason))
    }
  }

  function addProgress({ alternative, language, variant, field, text }: EditProgress) {
    const known = written.value.find((other) =>
      other.alternative === alternative && other.language === language && other.variant === variant && other.field === field)
    if (known) known.text += text
    else written.value.push({ alternative, language, variant, field, text })
  }

  function fail(message: string) {
    close()
    error.value = message
  }

  /** Gives the proposal up. The server needs no word about it. */
  function close() {
    running.abort()
    running = new AbortController()
    phase.value = 'idle'
    request.value = undefined
    plan.value = undefined
    written.value = []
    proposals.value = []
    error.value = ''
  }

  onScopeDispose(close)

  return { phase, place, request, plan, written, proposals, error, open, ask, close }
}
