import type { Campaign, Decision, Draft, Origin, Person } from '../campaign/campaign.ts'
import type { CampaignSummary } from '../campaign/summary.ts'
import type { VariantCounts } from '../content/variants.ts'
import type { HistoryPage, Revision } from '../history/history.ts'
import { getJSON, postJSON, putJSON } from './http.ts'

export function createCampaign(origin: Origin, draft: Draft): Promise<Campaign> {
  return postJSON('/campaigns', { ...origin, ...draft })
}

export function getCampaign(id: string): Promise<Campaign> {
  return getJSON(campaignPath(id))
}

/** The newest campaigns first. */
export async function listCampaigns(signal: AbortSignal): Promise<CampaignSummary[]> {
  return (await getJSON<{ campaigns: CampaignSummary[] }>('/campaigns', signal)).campaigns
}

/** One page of everything that the query finds, see docs/api/campaign-list.md. */
export interface CampaignPage {
  campaigns: CampaignSummary[]
  /** On all pages, but not counted beyond some number. */
  total: number
  total_is_minimum: boolean
  /** Null where there is nothing more. */
  previous_cursor: string | null
  next_cursor: string | null
}

export function searchCampaigns(query: string, signal: AbortSignal): Promise<CampaignPage> {
  return getJSON(`/campaigns/search?${query}`, signal)
}

/** Everybody who has created a campaign, by name. */
export async function listCreators(): Promise<Person[]> {
  return (await getJSON<{ creators: Person[] }>('/campaigns/creators')).creators
}

/** Ends the request for approval that the page shows, and is refused when there is another one. */
export function updateCampaign({ id, version, approval_requested_at }: Campaign, draft: Draft): Promise<Campaign> {
  return putJSON(campaignPath(id), { version, approval_requested_at, ...draft })
}

/** Asks for an approval of this version. Asking twice is safe and keeps the first request. */
export function requestApproval(id: string, version: number): Promise<Campaign> {
  return postJSON(`${campaignPath(id)}/request-approval`, { version })
}

/** Approving the same version for the same time twice is safe and queues the messages once. */
export function approveCampaign(id: string, version: number, decision: Decision): Promise<Campaign> {
  return postJSON(`${campaignPath(id)}/approve`, {
    version,
    gaps_accepted: decision.gapsAccepted,
    everyone_accepted: decision.everyoneAccepted,
    groups_accepted: decision.groupsAccepted,
    fallbacks_accepted: decision.fallbacksAccepted,
    scheduled_at: decision.scheduledAt,
  })
}

/** Says how an A/B test divides the customers, before and after the approval. */
export function countVariants(id: string, signal: AbortSignal): Promise<VariantCounts> {
  return getJSON(`${campaignPath(id)}/variants`, signal)
}

/** Stopping twice is safe. What was cancelled shows up in the progress. */
export function stopCampaign(id: string): Promise<Campaign> {
  return postJSON(`${campaignPath(id)}/stop`, {})
}

/** What has happened to a campaign, see docs/api/campaign-history.md. Grouped puts the edits that one person made in a row on one line. */
export function listHistory(id: string, grouped: boolean, cursor: string | undefined, signal: AbortSignal): Promise<HistoryPage> {
  const query = new URLSearchParams({ grouped: String(grouped), ...(cursor && { cursor }) })
  return getJSON(`${campaignPath(id)}/history?${query}`, signal)
}

/** Saves an old version once more, as the newest one. For a request it does the same as an update. */
export function restoreCampaign({ id, version, approval_requested_at }: Campaign, from: number): Promise<Campaign> {
  return postJSON(`${campaignPath(id)}/restore`, { version, from_version: from, approval_requested_at })
}

export function getRevision(id: string, version: number): Promise<Revision> {
  return getJSON(`${campaignPath(id)}/revisions/${version}`)
}

function campaignPath(id: string): string {
  return `/campaigns/${encodeURIComponent(id)}`
}
