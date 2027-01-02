<script setup lang="ts">
import { Ban, CircleAlert, CircleCheck, CircleDot, CircleStop, CircleX, Clock, History, MessageSquare, Pencil, Plus, Undo2, UserCheck } from '@lucide/vue'
import { computed, ref, type Component } from 'vue'

import { formatMoments } from '../format.ts'
import { describeEvent } from '../history/describeEvent.ts'
import type { EventKind, HistoryEvent } from '../history/history.ts'
import type { Restoring } from '../history/restore.ts'
import type { LoadRevision } from '../history/useRevisions.ts'
import ApprovedRevision from './ApprovedRevision.vue'
import RevisionComparison from './RevisionComparison.vue'

const props = defineProps<{
  event: HistoryEvent
  testing: boolean
  currentVersion: number
  loadRevision: LoadRevision
  /** Undefined when the campaign cannot change anymore. */
  restore?: Restoring
}>()

const open = ref(false)

const looks: Record<EventKind, { icon: Component; tone?: 'good' | 'warning' | 'danger' }> = {
  created: { icon: Plus },
  edited: { icon: Pencil },
  instructed: { icon: MessageSquare },
  restored: { icon: Undo2 },
  approval_requested: { icon: UserCheck },
  request_ended: { icon: CircleAlert, tone: 'warning' },
  approved: { icon: CircleCheck, tone: 'good' },
  scheduled: { icon: Clock },
  cancelled: { icon: CircleX, tone: 'danger' },
  stopped: { icon: CircleStop, tone: 'danger' },
  declined: { icon: Ban, tone: 'danger' },
  tracking_started: { icon: History },
}

const look = computed(() => looks[props.event.kind as EventKind] ?? { icon: CircleDot })
const description = computed(() => describeEvent(props.event, props.testing))

/** What the button of the line says, if there is something to open. */
const toggle = computed(() => {
  if (props.event.previous_version !== null) return { open: 'Karşılaştır', close: 'Karşılaştırmayı kapat' }
  return props.event.kind === 'approved' ? { open: 'Onaylanan hali gör', close: 'Onaylanan hali gizle' } : undefined
})
</script>

<template>
  <li>
    <div class="line">
      <component :is="look.icon" class="icon" :class="look.tone" :size="18" aria-hidden="true" />
      <div class="what">
        <p>
          <strong v-if="description.subject">{{ description.subject }}</strong> {{ description.text }}
        </p>
        <p v-if="description.detail" class="detail">{{ description.detail }}</p>
      </div>
      <time class="when" :datetime="event.at">{{ formatMoments(event.began_at, event.at) }}</time>
      <button v-if="toggle" class="compare" type="button" :aria-expanded="open" @click="open = !open">{{ open ? toggle.close : toggle.open }}</button>
    </div>
    <RevisionComparison
      v-if="open && event.previous_version !== null"
      :before="event.previous_version"
      :after="event.version"
      :currentVersion="currentVersion"
      :load="loadRevision"
      :restore="restore"
    />
    <ApprovedRevision v-else-if="open && toggle" :version="event.version" :load="loadRevision" />
  </li>
</template>

<style scoped src="./HistoryLine.css"></style>
