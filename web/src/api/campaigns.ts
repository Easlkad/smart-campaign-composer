import type { Campaign, Draft, Origin } from '../campaign/campaign.ts'
import { getJSON, postJSON, putJSON } from './http.ts'

export function createCampaign(origin: Origin, draft: Draft): Promise<Campaign> {
  return postJSON('/campaigns', { ...origin, ...draft })
}

export function getCampaign(id: string): Promise<Campaign> {
  return getJSON(campaignPath(id))
}

export function updateCampaign(id: string, version: number, draft: Draft): Promise<Campaign> {
  return putJSON(campaignPath(id), { version, ...draft })
}

/** Approving the same version twice is safe and queues the messages once. */
export function approveCampaign(id: string, version: number, gapsAccepted: boolean): Promise<Campaign> {
  return postJSON(`${campaignPath(id)}/approve`, { version, gaps_accepted: gapsAccepted })
}

function campaignPath(id: string): string {
  return `/campaigns/${encodeURIComponent(id)}`
}
