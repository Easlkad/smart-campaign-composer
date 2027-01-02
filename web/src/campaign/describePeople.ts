import type { Campaign } from './campaign.ts'

/** Says who did what with a campaign. Empty when nobody is known. */
export function describePeople({ created_by, approved_by, stopped_by }: Pick<Campaign, 'created_by' | 'approved_by' | 'stopped_by'>): string {
  return [
    created_by && `Oluşturan: ${created_by.name}`,
    approved_by && `Onaylayan: ${approved_by.name}`,
    stopped_by && `Durduran: ${stopped_by.name}`,
  ]
    .filter(Boolean)
    .join(' · ')
}
