import { stateOf, type CampaignState, type CampaignSummary } from './summary.ts'

type GroupName = 'active' | 'waiting' | 'past'

const groupOf: Record<CampaignState, GroupName> = {
  sending: 'active',
  stopping: 'active',
  draft: 'waiting',
  scheduled: 'waiting',
  finished: 'past',
  stopped: 'past',
  cancelled: 'past',
  declined: 'past',
}

/** Splits the list by what is left to happen. The order inside a group stays. */
export function groupCampaigns(campaigns: CampaignSummary[]): Record<GroupName, CampaignSummary[]> {
  const groups: Record<GroupName, CampaignSummary[]> = { active: [], waiting: [], past: [] }
  for (const campaign of campaigns) {
    groups[groupOf[stateOf(campaign)]].push(campaign)
  }
  return groups
}
