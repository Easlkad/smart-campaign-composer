import type { TextState } from './textDraft.ts'

export interface Rewrite {
  texts: TextState[]
  /** Only texts that are missing or were written for another audience. */
  onlyNeeded: boolean
}

/**
 * Chooses what a click on the button for all texts writes again: what needs
 * it, or else everything. What the marketer has edited is never among them.
 * Nor is a text that nobody in the audience would get.
 */
export function planRewrite(states: TextState[], neededLanguages: string[]): Rewrite {
  const replaceable = states.filter((state) => !state.edited && neededLanguages.includes(state.language))
  const needed = replaceable.filter((state) => state.phase === 'empty' || state.outdated)
  const chosen = needed.length > 0 ? needed : replaceable
  // Text B has to differ from text A, so it is never older.
  const followsA = ({ language, variant }: TextState) =>
    variant === 'b' && chosen.some((other) => other.variant === 'a' && other.language === language)
  return {
    texts: replaceable.filter((state) => chosen.includes(state) || followsA(state)),
    onlyNeeded: needed.length > 0,
  }
}
