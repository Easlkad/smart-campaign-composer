import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'

import { listReadings } from '../api/segments.ts'
import { groupsOf, type Reading, type Rule } from './rule.ts'

/**
 * Asks how the "or" of a rule is meant. The rule is undefined when there is
 * nothing to ask, such as after the approval.
 */
export function useReadings(rule: () => Rule | undefined) {
  /** The ways to read the rule. It is one of them. */
  const readings = shallowRef<Reading[]>([])
  const failed = ref(false)
  /** Whether the marketer has said that the current rule is meant. */
  const accepted = ref(false)

  const current = computed(() => readings.value.find((reading) => sameRule(reading.rule, rule())))
  const unanswered = computed(() => hasOr(rule()) && !accepted.value)
  let request = new AbortController()

  // An answer never outlives its rule, so this may not wait for the next render.
  watch(rule, update, { immediate: true, flush: 'sync' })
  onScopeDispose(() => request.abort())

  function update() {
    accepted.value = false
    // Changing to the other reading keeps both, so that the marketer can go back.
    if (current.value === undefined) {
      load()
    }
  }

  async function load() {
    request.abort()
    request = new AbortController()
    readings.value = []
    failed.value = false
    const asked = rule()
    if (asked === undefined || !hasOr(asked)) {
      return
    }
    const { signal } = request
    try {
      const answer = await listReadings(asked, signal)
      if (!signal.aborted) {
        readings.value = answer
      }
    } catch {
      if (!signal.aborted) {
        failed.value = true
      }
    }
  }

  /** Accepts a reading. Apply has to make its rule the current one. */
  async function choose(reading: Reading, apply: (rule: Rule) => Promise<boolean>) {
    if (sameRule(reading.rule, rule()) || (await apply(reading.rule))) {
      accepted.value = sameRule(reading.rule, rule())
    }
  }

  return { readings, current, failed, accepted, unanswered, load, choose }
}

function hasOr(rule?: Rule): boolean {
  return rule !== undefined && groupsOf(rule).length > 0
}

/** Both rules come from the server, which always writes them the same way. */
function sameRule(one: Rule, other?: Rule): boolean {
  return JSON.stringify(one) === JSON.stringify(other)
}
