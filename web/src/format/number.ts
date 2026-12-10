/** Parses user text such as "12,34,567.50" (grouping commas stripped); null when empty or not a number. */
export function parseNumber(s: string): number | null {
  const t = s.replace(/,/g, '').trim()
  if (t === '') return null
  const n = Number(t)
  return Number.isFinite(n) ? n : null
}

/** en-IN (lakh/crore) grouping. `minDecimals` defaults to `decimals`. Empty string for null/blank/invalid. */
export function formatLakh(n: number | string | null | undefined, decimals = 2, minDecimals = decimals): string {
  if (n === null || n === undefined) return ''
  const v = typeof n === 'number' ? n : parseNumber(n)
  if (v === null || !Number.isFinite(v)) return ''
  return new Intl.NumberFormat('en-IN', { minimumFractionDigits: minDecimals, maximumFractionDigits: decimals }).format(v)
}
