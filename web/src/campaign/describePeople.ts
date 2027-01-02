import type { Campaign } from './campaign.ts'

type People = Pick<Campaign, 'created_by' | 'approval_requested_by' | 'approved_by' | 'stopped_by'>

/** Says who did what with a campaign. Empty when nobody is known. */
export function describePeople({ created_by, approval_requested_by, approved_by, stopped_by }: People): string {
  return [
    created_by && `Oluşturan: ${created_by.name}`,
    approval_requested_by && `Onaya gönderen: ${approval_requested_by.name}`,
    approved_by && `Onaylayan: ${approved_by.name}`,
    stopped_by && `Durduran: ${stopped_by.name}`,
  ]
    .filter(Boolean)
    .join(' · ')
}
