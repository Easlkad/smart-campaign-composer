import { stateOf, type CampaignState, type CampaignSummary } from './summary.ts'

type GroupName = 'active' | 'requested' | 'waiting' | 'past'

const groupOf: Record<CampaignState, GroupName> = {
  sending: 'active',
  stopping: 'active',
  requested: 'requested',
  draft: 'waiting',
  scheduled: 'waiting',
  finished: 'past',
  stopped: 'past',
  cancelled: 'past',
  declined: 'past',
}

/** Splits the list by what is left to happen. The order stays, but whoever waits for an approval the longest comes first. */
export function groupCampaigns(campaigns: CampaignSummary[]): Record<GroupName, CampaignSummary[]> {
  const groups: Record<GroupName, CampaignSummary[]> = { active: [], requested: [], waiting: [], past: [] }
  for (const campaign of campaigns) {
    groups[groupOf[stateOf(campaign)]].push(campaign)
  }
  groups.requested.sort((one, other) => Date.parse(one.approval_requested_at!) - Date.parse(other.approval_requested_at!))
  return groups
}
