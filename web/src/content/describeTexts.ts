import type { TextState } from './textDraft.ts'

/** Says what is wrong with texts that may not be on the screen, the worst first. */
export function describeTexts(states: TextState[]): string {
  const found = new Set(states.map(describe))
  return ['yazılıyor', 'yazılamadı', 'yok', 'hatalı'].find((word) => found.has(word)) ?? ''
}

function describe({ phase, error, review }: TextState): string {
  if (phase === 'writing') return 'yazılıyor'
  if (phase === 'empty') return error === '' ? 'yok' : 'yazılamadı'
  return review && review.problems.length > 0 ? 'hatalı' : ''
}
