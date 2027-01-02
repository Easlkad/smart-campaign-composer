import { computed, onScopeDispose, ref, shallowRef } from 'vue'

import { approveCampaign, createCampaign, getCampaign, requestApproval, restoreCampaign, updateCampaign } from '../api/campaigns.ts'
import { errorMessage, restoreErrorMessage } from '../api/errorMessage.ts'
import { ApiError } from '../api/http.ts'
import type { RestoreResult } from '../history/restore.ts'
import type { Campaign, Decision, Draft, Origin } from './campaign.ts'

const saveDelayMs = 500
const notSaved = 'Son değişiklikleriniz kaydedilemediği için eski sürüme dönülmedi. Önce kaydetme sorununu çözün.'
const undecided: Decision = { gapsAccepted: false, everyoneAccepted: false, groupsAccepted: false, fallbacksAccepted: [], scheduledAt: null }

/** What can be tried again after it has failed, besides saving. */
type RepeatableStep = 'request' | 'approve'

/** Keeps the campaign on the server in step with the page. */
export function useCampaign() {
  /** The campaign as the server knows it. */
  const saved = shallowRef<Campaign>()
  /** An edit that the server does not have yet. */
  const unsaved = shallowRef<Draft>()
  const busy = ref(false)
  const error = ref('')
  /** The campaign was changed or approved somewhere else. */
  const outdated = ref(false)

  const approved = computed(() => typeof saved.value?.approved_at === 'string')
  const upToDate = computed(
    () => saved.value !== undefined && unsaved.value === undefined && !busy.value && !outdated.value,
  )

  let origin: Origin | undefined
  let decision = undecided
  let lastStep: RepeatableStep | undefined
  let saveTimer: ReturnType<typeof setTimeout> | undefined
  // Answers to requests of an earlier campaign are ignored.
  let session = 0
  let running: Promise<boolean> | undefined

  function clear() {
    clearTimeout(saveTimer)
    session++
    origin = undefined
    decision = undecided
    lastStep = undefined
    saved.value = undefined
    unsaved.value = undefined
    busy.value = false
    error.value = ''
    outdated.value = false
  }

  /** Runs one request at a time. The next save needs the version of this one. */
  function run(request: () => Promise<Campaign>): Promise<boolean> {
    running = perform(request)
    return running
  }

  async function perform(request: () => Promise<Campaign>): Promise<boolean> {
    const startedIn = session
    busy.value = true
    error.value = ''
    try {
      const campaign = await request()
      if (session !== startedIn) {
        return false
      }
      saved.value = campaign
      return true
    } catch (reason) {
      if (session === startedIn) {
        error.value = errorMessage(reason)
        outdated.value = isOutdated(reason)
      }
      return false
    } finally {
      if (session === startedIn) {
        busy.value = false
      }
    }
  }

  async function load(id: string): Promise<boolean> {
    clear()
    return run(() => getCampaign(id))
  }

  function create(newOrigin: Origin, draft: Draft): Promise<void> {
    clear()
    origin = newOrigin
    unsaved.value = draft
    return save()
  }

  /** Changes what a campaign is created with, in case that is still to happen. */
  function changeOrigin(newOrigin: Origin) {
    origin = newOrigin
  }

  function saveSoon(draft: Draft) {
    unsaved.value = draft
    clearTimeout(saveTimer)
    saveTimer = setTimeout(save, saveDelayMs)
  }

  async function save(): Promise<void> {
    const draft = unsaved.value
    if (draft === undefined || busy.value || outdated.value || !(await run(() => send(draft)))) {
      return
    }
    if (unsaved.value === draft) {
      unsaved.value = undefined
    } else {
      await save()
    }
  }

  /** Sends the last edit without waiting any longer. Returns whether the server has everything. */
  async function saveNow(): Promise<boolean> {
    clearTimeout(saveTimer)
    while (busy.value) {
      await running
    }
    await save()
    return unsaved.value === undefined
  }

  function send(draft: Draft): Promise<Campaign> {
    if (saved.value) {
      return updateCampaign(saved.value.id, saved.value.version, draft)
    }
    if (origin) {
      return createCampaign(origin, draft)
    }
    throw new Error('there is no campaign to save')
  }

  /** Repeats what has failed, unless another step has become the right one. */
  async function retry(step?: RepeatableStep) {
    if (unsaved.value) {
      await save()
    } else if (step === undefined || step !== lastStep) {
      error.value = ''
    } else if (step === 'approve') {
      await approve()
    } else {
      await request()
    }
  }

  /** Asks somebody else to approve the campaign as it is now. */
  async function request() {
    const campaign = saved.value
    if (campaign !== undefined && upToDate.value) {
      lastStep = 'request'
      await run(() => requestApproval(campaign.id, campaign.version))
    }
  }

  /** Without an argument it repeats what the marketer has decided before. */
  async function approve(newDecision = decision) {
    const campaign = saved.value
    if (campaign !== undefined && upToDate.value) {
      decision = newDecision
      lastStep = 'approve'
      await run(() => approveCampaign(campaign.id, campaign.version, newDecision))
    }
  }

  /**
   * Learns what others have done. Only a new version would be noticed by the
   * next save, but not that somebody has asked for an approval.
   */
  async function refresh(): Promise<string> {
    if (!(await saveNow())) return whyNotSaved()
    const before = saved.value
    if (before === undefined) return ''
    try {
      const now = await getCampaign(before.id)
      if (saved.value !== before || busy.value || unsaved.value) return '' // An edit on this page was faster.
      if (now.version === before.version && now.approved_at === before.approved_at) {
        saved.value = now
        return ''
      }
      // Taking it over would let the next save overwrite what somebody else has done.
      return stopSaving(new ApiError(now.approved_at === null ? 'version_conflict' : 'already_approved'))
    } catch (reason) {
      return errorMessage(reason)
    }
  }

  /** Returns to an old version. The last edit is saved before, so that it stays in the history. */
  async function restore(from: number): Promise<RestoreResult> {
    if (!(await saveNow())) return { error: whyNotSaved(), changed: false }
    const before = saved.value
    if (before === undefined || !upToDate.value) return { error: error.value || notSaved, changed: false }
    let refused = ''
    const done = await run(async () => {
      try {
        return await restoreCampaign(before.id, before.version, from)
      } catch (reason) {
        if (isOutdated(reason)) throw reason
        // The campaign is as it was, so only the question has to say so.
        refused = restoreErrorMessage(reason)
        return before
      }
    })
    return { error: done ? refused : error.value, changed: done && saved.value?.version !== before.version }
  }

  function whyNotSaved(): string {
    return outdated.value ? error.value : notSaved
  }

  function stopSaving(reason: unknown): string {
    outdated.value = true
    error.value = errorMessage(reason)
    return error.value
  }

  /** Takes over what another part of the page has done with the campaign. */
  function replace(campaign: Campaign) {
    if (campaign.id === saved.value?.id) {
      saved.value = campaign
    }
  }

  /** A new decision makes the refusal of the last one meaningless. */
  function changeDecision() {
    if (upToDate.value) {
      error.value = ''
    }
  }

  // Whoever leaves the page has seen the last edit on the screen, so it is
  // still sent. A save that is already running takes it along.
  onScopeDispose(() => {
    clearTimeout(saveTimer)
    void save()
  })

  return { saved, unsaved, busy, error, outdated, approved, upToDate, load, create, changeOrigin, saveSoon, save, saveNow, request, approve, refresh, restore, replace, changeDecision, retry, clear }
}

function isOutdated(reason: unknown): boolean {
  return reason instanceof ApiError && ['version_conflict', 'already_approved', 'approval_not_requested', 'other_schedule'].includes(reason.code)
}
