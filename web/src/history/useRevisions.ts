import { computed, shallowRef, watch } from 'vue'

import { getRevision } from '../api/campaigns.ts'
import { errorMessage } from '../api/errorMessage.ts'
import { compareRevisions } from './compareRevisions.ts'
import type { Revision } from './history.ts'

export type LoadRevision = (version: number) => Promise<Revision>

/** Loads every version of a campaign only once, because a version never changes. */
export function createRevisions(campaignID: string): LoadRevision {
  const revisions = new Map<number, Promise<Revision>>()
  return (version) => {
    const known = revisions.get(version)
    if (known) return known
    const revision = getRevision(campaignID, version)
    revisions.set(version, revision)
    revision.catch(() => revisions.delete(version)) // It can be tried again.
    return revision
  }
}

/** Compares two versions, and others as soon as they are asked for. */
export function useComparison(load: LoadRevision, versions: () => [before: number, after: number]) {
  const revisions = shallowRef<[Revision, Revision]>()
  const error = shallowRef('')
  const comparison = computed(() => revisions.value && compareRevisions(...revisions.value))
  let latest = 0

  async function compare() {
    const turn = ++latest
    error.value = ''
    const [before, after] = versions()
    try {
      const loaded = await Promise.all([load(before), load(after)])
      if (turn === latest) revisions.value = loaded
    } catch (reason) {
      if (turn === latest) error.value = errorMessage(reason)
    }
  }

  watch(() => versions().join(), compare, { immediate: true })

  return { revisions, comparison, error, retry: compare }
}
