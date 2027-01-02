import { getJSON } from './http.ts'

export interface ExampleBrief {
  title: string
  text: string
}

export interface Info {
  /** The name of the model, or "mock". */
  llm: string
  examples: ExampleBrief[]
  /** Messages may link only to these sites. Without any, no link is allowed. */
  trusted_sites: string[]
  /** The languages that a campaign can be written in, besides the one of its brief. */
  languages: string[]
}

export function getInfo(): Promise<Info> {
  return getJSON('/info')
}
