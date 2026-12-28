import { getJSON } from './http.ts'

export interface Info {
  /** The model name, or "mock" when the api runs without an API key. */
  llm: string
}

export function getInfo(): Promise<Info> {
  return getJSON('/info')
}
