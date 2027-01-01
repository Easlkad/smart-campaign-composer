import type { Variant, VariantCounts } from '../content/variants.ts'
import { formatNumber } from '../format.ts'
import { countAll, type Progress } from './progress.ts'

/** The result of each text: its people and how many of its messages were sent. */
export function describeVariants(progress: Progress | undefined, counts: VariantCounts | undefined) {
  return (['a', 'b'] as const).map((variant) => ({
    variant,
    people: counts ? formatNumber(counts[variant].people) : '…',
    sms: describeSent(variant, 'sms', progress, counts),
    email: describeSent(variant, 'email', progress, counts),
  }))
}

function describeSent(
  variant: Variant, channel: 'sms' | 'email', progress: Progress | undefined, counts: VariantCounts | undefined,
): string {
  if (progress?.variants) {
    const { sent } = progress.variants[variant][channel]
    return `${formatNumber(sent)} / ${formatNumber(countAll(progress.variants[variant][channel]))}`
  }
  // Before a scheduled start nothing is counted yet, but the messages exist.
  return progress && counts ? `0 / ${formatNumber(counts[variant][channel])}` : '…'
}
