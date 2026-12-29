// The JSON shape of backend/internal/campaign/summary.go.
export interface CampaignSummary {
  id: string
  brief: string
  created_at: string
  approved_at: string | null
  scheduled_at: string | null
  stopped_at: string | null
  /** False until the scheduled start, and for good when the campaign was stopped before it. */
  started: boolean
  messages: number
  waiting: number
  sent: number
}

export type CampaignState = 'draft' | 'scheduled' | 'cancelled' | 'sending' | 'finished' | 'stopping' | 'stopped'

export function stateOf(campaign: CampaignSummary): CampaignState {
  if (campaign.approved_at === null) return 'draft'
  if (!campaign.started) return campaign.stopped_at === null ? 'scheduled' : 'cancelled'
  const waiting = campaign.waiting > 0
  if (campaign.stopped_at !== null) return waiting ? 'stopping' : 'stopped'
  return waiting ? 'sending' : 'finished'
}
