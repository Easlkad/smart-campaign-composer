import type { Campaign } from '../campaign/campaign.ts'
import type { EditPlan, EditProgress, EditProposal, EditRequest } from '../edits/edits.ts'
import { readEvents } from './events.ts'
import { ApiError, post, postJSON } from './http.ts'

export interface EditListener {
  onPlan: (plan: EditPlan) => void
  onProgress: (progress: EditProgress) => void
}

/** Asks for a change of the saved campaign, which stays as it is. Several proposals are alternatives to each other. */
export async function proposeEdit({ id, version }: Campaign, request: EditRequest, { onPlan, onProgress }: EditListener, signal: AbortSignal): Promise<EditProposal[]> {
  const response = await post(editsPath(id), { version, ...request }, signal)
  const proposals: EditProposal[] = []
  let expected = 1
  for await (const { name, data } of response.body ? readEvents(response.body) : []) {
    switch (name) {
      case 'plan': {
        const plan = JSON.parse(data) as EditPlan
        expected = plan.alternatives
        onPlan(plan)
        break
      }
      case 'progress':
        onProgress(JSON.parse(data) as EditProgress)
        break
      case 'proposal':
        proposals.push(JSON.parse(data) as EditProposal)
        break
      case 'error': {
        const { code, details } = JSON.parse(data) as { code: string; details?: unknown }
        throw new ApiError(code, details)
      }
    }
  }
  if (proposals.length < expected) {
    throw new ApiError('interrupted')
  }
  return proposals
}

/** Saves a whole proposal. The server has kept it, so nothing of it is sent back. */
export function acceptProposal({ id, approval_requested_at }: Campaign, proposalId: string): Promise<Campaign> {
  return postJSON(`${editsPath(id)}/accept`, { proposal_id: proposalId, approval_requested_at })
}

function editsPath(id: string): string {
  return `/campaigns/${encodeURIComponent(id)}/edits`
}
