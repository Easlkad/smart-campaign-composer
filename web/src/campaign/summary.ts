import type { Person } from './campaign.ts'

// The JSON shape of backend/internal/campaign/summary.go.
export interface CampaignSummary {
  id: string
  brief: string
  created_at: string
  created_by: Person | null
  approval_requested_at: string | null
  approval_requested_by: Person | null
  approved_at: string | null
  scheduled_at: string | null
  stopped_at: string | null
  /** Why the campaign can never be approved, empty otherwise. */
  declined: string
  /** False until the scheduled start, and for good when the campaign was stopped before it. */
  started: boolean
  messages: number
  waiting: number
  sent: number
}

/** In the order in which a campaign goes through them. */
export const campaignStates = ['draft', 'requested', 'scheduled', 'sending', 'finished', 'stopping', 'stopped', 'cancelled', 'declined'] as const

export type CampaignState = (typeof campaignStates)[number]

export function stateOf(campaign: CampaignSummary): CampaignState {
  if (campaign.approved_at === null) {
    if (campaign.declined !== '') return 'declined'
    return campaign.approval_requested_at === null ? 'draft' : 'requested'
  }
  if (!campaign.started) return campaign.stopped_at === null ? 'scheduled' : 'cancelled'
  const waiting = campaign.waiting > 0
  if (campaign.stopped_at !== null) return waiting ? 'stopping' : 'stopped'
  return waiting ? 'sending' : 'finished'
}
