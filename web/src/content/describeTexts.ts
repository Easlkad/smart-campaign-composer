import { needsCheck, type TextState } from './textDraft.ts'

/** Says what is wrong with texts that may not be on the screen, the worst first. */
export function describeTexts(states: TextState[]): string {
  const found = new Set(states.map(describe))
  return ['yazılıyor', 'yazılamadı', 'yok', 'hatalı', 'kontrol edin'].find((word) => found.has(word)) ?? ''
}

function describe(state: TextState): string {
  const { phase, error, review } = state
  if (phase === 'writing') return 'yazılıyor'
  if (phase === 'empty') return error === '' ? 'yok' : 'yazılamadı'
  if (review && review.problems.length > 0) return 'hatalı'
  return needsCheck(state) ? 'kontrol edin' : ''
}
