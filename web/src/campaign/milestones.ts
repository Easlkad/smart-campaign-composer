import { formatMoment, formatNumber } from '../format.ts'
import { countAll, type Progress } from '../progress/progress.ts'
import type { Campaign, Person } from './campaign.ts'

/** One thing that has happened to a campaign, in a few words. */
export interface Milestone {
  label: string
  /** The person, the time or the number that counts. */
  value: string
  detail: string
}

type Times = Pick<Campaign, 'created_at' | 'created_by' | 'approval_requested_at' | 'approval_requested_by' | 'approved_at' | 'approved_by' | 'scheduled_at' | 'stopped_at' | 'stopped_by'>

/** Lists only what has happened, in its order. */
export function listMilestones(campaign: Times, progress: Progress | undefined, now = new Date()): Milestone[] {
  const { scheduled_at } = campaign
  // The campaign was read before somebody else has stopped it.
  const { stopped_at, stopped_by } = campaign.stopped_at === null && progress?.stopped_at ? progress : campaign
  const beforeStart = scheduled_at !== null && stopped_at !== null && Date.parse(stopped_at) < Date.parse(scheduled_at)
  const steps: [string, string | null, Person | null][] = [
    ['Oluşturan', campaign.created_at, campaign.created_by],
    ['Onaya gönderen', campaign.approval_requested_at, campaign.approval_requested_by],
    ['Onaylayan', campaign.approved_at, campaign.approved_by],
    [beforeStart ? 'İptal eden' : 'Durduran', stopped_at, stopped_by],
  ]
  const milestones = steps.flatMap(([label, at, by]) =>
    // Nobody is known for what happened before there were users.
    at === null ? [] : [{ label, value: by?.name ?? 'Bilinmiyor', detail: formatMoment(at, now) }],
  )
  // A stopped campaign ends with its stop.
  if (progress?.finished_at && stopped_at === null) {
    milestones.push({ label: 'Tamamlanma', value: formatMoment(progress.finished_at, now), detail: '' })
  }
  return progress?.started ? [...milestones, describeSent(progress)] : milestones
}

function describeSent({ sms, email }: Progress): Milestone {
  return { label: 'Gönderilen', value: formatNumber(sms.sent + email.sent), detail: `/ ${formatNumber(countAll(sms) + countAll(email))} mesaj` }
}
