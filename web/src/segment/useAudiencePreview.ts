import { onScopeDispose, ref, shallowRef, watch } from 'vue'

import { countAudience } from '../api/segments.ts'
import type { Audience, Rule } from './rule.ts'

const countDelayMs = 500

/** What the number on the screen stands for. */
export type PreviewPhase = 'unchanged' | 'counting' | 'counted' | 'invalid' | 'failed'

/**
 * Counts the customers of a rule while it is being edited, without applying
 * it. The rule is undefined as long as it has a mistake.
 */
export function useAudiencePreview(rule: () => Rule | undefined, language: string, current: Audience) {
  const phase = ref<PreviewPhase>('unchanged')
  /** The last known count, which belongs to an older rule unless it is counted. */
  const audience = shallowRef(current)

  const encode = () => JSON.stringify(rule())
  const original = encode()
  let timer: ReturnType<typeof setTimeout> | undefined
  let request = new AbortController()

  function stop() {
    clearTimeout(timer)
    request.abort()
  }

  watch(encode, (encoded) => {
    stop()
    const edited = rule()
    if (edited === undefined) {
      phase.value = 'invalid'
    } else if (encoded === original) {
      phase.value = 'unchanged'
      audience.value = current
    } else {
      phase.value = 'counting'
      timer = setTimeout(() => count(edited), countDelayMs)
    }
  })

  async function count(edited: Rule) {
    request = new AbortController()
    const { signal } = request
    try {
      const counted = await countAudience(edited, language, signal)
      if (!signal.aborted) {
        audience.value = counted
        phase.value = 'counted'
      }
    } catch {
      if (!signal.aborted) {
        phase.value = 'failed'
      }
    }
  }

  onScopeDispose(stop)

  return { phase, audience }
}
