import { shallowRef, watch } from 'vue'

import { getRevision } from '../api/campaigns.ts'
import { errorMessage } from '../api/errorMessage.ts'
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

/** Shows some versions, and others as soon as they are asked for. */
export function useRevisions(load: LoadRevision, versions: () => number[]) {
  const revisions = shallowRef<Revision[]>()
  const error = shallowRef('')
  let latest = 0

  async function show() {
    const turn = ++latest
    error.value = ''
    try {
      const loaded = await Promise.all(versions().map(load))
      if (turn === latest) revisions.value = loaded
    } catch (reason) {
      if (turn === latest) error.value = errorMessage(reason)
    }
  }

  watch(() => versions().join(), show, { immediate: true })

  return { revisions, error, retry: show }
}
