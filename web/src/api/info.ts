import { getJSON } from './http.ts'

export interface ExampleBrief {
  title: string
  text: string
}

export interface Info {
  /** The name of the model, or "mock". */
  llm: string
  examples: ExampleBrief[]
}

export function getInfo(): Promise<Info> {
  return getJSON('/info')
}
