import { campaignStates, type CampaignState } from './summary.ts'

/** What the list shows. Every field is empty when it does not matter. */
export interface CampaignFilters {
  /** Part of the brief. */
  text: string
  states: CampaignState[]
  /** A user name. */
  creator: string
  /** The first and the last day, like 2026-12-31. */
  createdFrom: string
  createdTo: string
  order: 'newest' | 'oldest'
  /** Shows the plain list also when nothing is filtered. */
  all: boolean
}

export const noFilters: Readonly<CampaignFilters> = { text: '', states: [], creator: '', createdFrom: '', createdTo: '', order: 'newest', all: false }

/** The same limit as in the backend. */
export const maxTextLength = 200

/** Reads an address. Somebody may have changed it by hand, so what makes no sense is left out. */
export function readFilters(search: string): CampaignFilters {
  const parameters = new URLSearchParams(search)
  const chosen = parameters.getAll('status')
  const createdFrom = readDay(parameters.get('created_from'))
  const createdTo = readDay(parameters.get('created_to'))
  const reversed = areReversed(createdFrom, createdTo)
  return {
    text: (parameters.get('q') ?? '').trim().slice(0, maxTextLength),
    states: campaignStates.filter((state) => chosen.includes(state)),
    creator: parameters.get('created_by') ?? '',
    createdFrom: reversed ? '' : createdFrom,
    createdTo: reversed ? '' : createdTo,
    order: parameters.get('sort') === 'oldest' ? 'oldest' : 'newest',
    all: parameters.get('view') === 'all',
  }
}

/** The address of the first page. */
export function writeFilters(filters: CampaignFilters): string {
  const parameters = toParameters(filters)
  if (filters.all) parameters.set('view', 'all')
  return parameters.toString()
}

/** The address of another page with the same filters. */
export function turnPage(search: string, cursor: string): string {
  const parameters = new URLSearchParams(writeFilters(readFilters(search)))
  parameters.set('cursor', cursor)
  return parameters.toString()
}

export function isFiltered(filters: CampaignFilters): boolean {
  return toParameters(filters).size > 0
}

/** What the api is asked for, or undefined for the campaigns in their groups. */
export function readQuery(search: string): string | undefined {
  const filters = readFilters(search)
  if (!filters.all && !isFiltered(filters)) return undefined
  const parameters = toParameters(filters)
  const cursor = new URLSearchParams(search).get('cursor')
  if (cursor) parameters.set('cursor', cursor)
  return parameters.toString()
}

/** The address uses the same names as the api, see docs/api/campaign-list.md. */
function toParameters(filters: CampaignFilters): URLSearchParams {
  const parameters = new URLSearchParams()
  if (filters.text) parameters.set('q', filters.text)
  for (const state of filters.states) parameters.append('status', state)
  if (filters.creator) parameters.set('created_by', filters.creator)
  if (filters.createdFrom) parameters.set('created_from', filters.createdFrom)
  if (filters.createdTo) parameters.set('created_to', filters.createdTo)
  if (filters.order !== noFilters.order) parameters.set('sort', filters.order)
  return parameters
}

/** Days in this form are in the same order as their texts. */
export function areReversed(from: string, to: string): boolean {
  return from !== '' && to !== '' && from > to
}

function readDay(value: string | null): string {
  if (value === null || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return ''
  const day = new Date(`${value}T00:00:00Z`)
  // The 31st of February would become a day in March.
  return !Number.isNaN(day.getTime()) && day.toISOString().startsWith(value) ? value : ''
}
