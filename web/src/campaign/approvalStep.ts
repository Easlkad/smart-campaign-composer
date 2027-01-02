import type { User } from '../session/user.ts'
import type { Campaign } from './campaign.ts'

/** What the user can do next to get a campaign approved. */
export type ApprovalStep = 'request' | 'wait' | 'approve'

/**
 * Whoever may approve decides about their own campaigns at once, and about
 * those of others after a request. Without a campaign it is still to be saved,
 * which makes the user its creator.
 */
export function findApprovalStep(user: User | undefined, campaign: Campaign | undefined): ApprovalStep {
  const requested = campaign !== undefined && isRequested(campaign)
  if (user?.can_approve !== true) return requested ? 'wait' : 'request'
  const own = campaign === undefined || campaign.created_by?.username === user.username
  return own || requested ? 'approve' : 'request'
}

/** Whether somebody waits for the approval of exactly this version. */
export function isRequested(campaign: Campaign): boolean {
  return campaign.approval_requested_at !== null && campaign.approved_at === null && campaign.declined === ''
}
