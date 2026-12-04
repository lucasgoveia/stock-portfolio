/** Where a PEG growth figure came from, in words; "manual" is a typed value. */
export const GROWTH_SOURCE_LABEL: Record<string, string> = {
  consensus_3_5y: 'consensus 3-5 year EPS growth',
  consensus_2y: 'consensus 2-year EPS growth',
  historical: 'historical net income growth',
  manual: 'manually entered growth',
}

/** A positive decimal string as an integer and its number of decimals, or null. */
function parts(v: string): { n: bigint; scale: number } | null {
  if (!/^\d+(\.\d+)?$/.test(v)) return null
  const [int = '0', dec = ''] = v.split('.')
  return { n: BigInt(int + dec), scale: dec.length }
}

/**
 * PEG fair value per share: target PEG x EPS growth in percent x forward EPS, as
 * a decimal string rounded to 4 places (half up), computed on integers so no float
 * touches the money. All three are plain positive decimals; growth is in percent
 * (20 for 20%). Returns null when an input is not a positive number.
 */
export function pegValue(forwardEps: string, growthPercent: string, targetPeg: string): string | null {
  const a = parts(forwardEps)
  const b = parts(growthPercent)
  const c = parts(targetPeg)
  if (!a || !b || !c || a.n === 0n || b.n === 0n || c.n === 0n) return null
  const scale = a.scale + b.scale + c.scale
  let n = a.n * b.n * c.n
  const keep = 4
  if (scale > keep) {
    const div = 10n ** BigInt(scale - keep)
    n = (n + div / 2n) / div
  } else {
    n *= 10n ** BigInt(keep - scale)
  }
  const s = n.toString().padStart(keep + 1, '0')
  const out = `${s.slice(0, -keep)}.${s.slice(-keep)}`.replace(/\.?0+$/, '')
  return out
}
