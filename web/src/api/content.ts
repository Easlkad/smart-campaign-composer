import type { Content, ContentDraft, ContentProgress } from '../content/content.ts'
import type { Rule } from '../segment/rule.ts'
import { readEvents } from './events.ts'
import { ApiError, post, postJSON } from './http.ts'

/** What the texts are written for. */
export interface Campaign {
  brief: string
  rule: Rule
}

/** Reports the texts while they are being written, then returns the checked draft. */
export async function composeContent(
  campaign: Campaign,
  onProgress: (progress: ContentProgress) => void,
  signal: AbortSignal,
): Promise<ContentDraft> {
  const response = await post('/content/compose', campaign, signal)
  if (response.body === null) {
    throw new ApiError('unreachable')
  }
  for await (const { name, data } of readEvents(response.body)) {
    switch (name) {
      case 'progress':
        onProgress(JSON.parse(data) as ContentProgress)
        break
      case 'draft':
        return JSON.parse(data) as ContentDraft
      case 'error':
        throw new ApiError((JSON.parse(data) as { code: string }).code)
    }
  }
  // The connection was closed before the draft arrived.
  throw new ApiError('interrupted')
}

export function checkContent(campaign: Campaign, content: Content, signal: AbortSignal): Promise<ContentDraft> {
  return postJSON('/content/check', { ...campaign, content }, signal)
}
