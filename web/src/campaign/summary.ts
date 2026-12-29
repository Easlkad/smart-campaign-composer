// The JSON shape of backend/internal/campaign/summary.go.
export interface CampaignSummary {
  id: string
  brief: string
  created_at: string
  approved_at: string | null
  messages: number
  waiting: number
  sent: number
}

export type CampaignState = 'draft' | 'sending' | 'finished'

export function stateOf(campaign: CampaignSummary): CampaignState {
  if (campaign.approved_at === null) return 'draft'
  return campaign.waiting > 0 ? 'sending' : 'finished'
}
