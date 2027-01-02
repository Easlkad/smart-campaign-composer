import type { StoredInstruction } from '../campaign/campaign.ts'
import type { Content, ContentDraft, ContentProgress } from '../content/content.ts'
import type { Angle, Variant } from '../content/variants.ts'
import type { Rule } from '../segment/rule.ts'
import { readEvents } from './events.ts'
import { ApiError, post, postJSON } from './http.ts'

/** What a text is written for. */
export interface TextTask {
  brief: string
  rule: Rule
  language: string
  variant: Variant
  /** The language of the brief. Customers without a text of their own get it. */
  main_language: string
  /** All languages of the campaign. They decide which customers the previews show. */
  languages: string[]
  /** All of them: the server picks those whose scope covers this language, variant and field. */
  instructions: StoredInstruction[]
}

/** What makes text B of an A/B test different from text A in the same language. */
export interface Alternative {
  angle: Angle
  original: Content
}

/** Reports the text while it is being written, then returns the checked draft. */
export async function composeContent(
  /** A saved campaign that is refused can never be approved, so the server has to know it. */
  task: TextTask & { alternative?: Alternative; campaign_id?: string },
  onProgress: (progress: ContentProgress) => void,
  signal: AbortSignal,
): Promise<ContentDraft> {
  const response = await post('/content/compose', task, signal)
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
      case 'error': {
        const { code, details } = JSON.parse(data) as { code: string; details?: unknown }
        throw new ApiError(code, details)
      }
    }
  }
  // The connection was closed before the draft arrived.
  throw new ApiError('interrupted')
}

/** Also compares the audience of the task to the one that the text was written for. */
export function checkContent(task: TextTask & { alternative?: Alternative }, content: Content, writtenFor: Rule, signal: AbortSignal): Promise<ContentDraft> {
  return postJSON('/content/check', { ...task, content, written_for: writtenFor }, signal)
}
