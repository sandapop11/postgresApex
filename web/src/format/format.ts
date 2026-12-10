import { formatLakh } from './number'
import { adToBs } from './nepali'

const p2 = (n: number) => String(n).padStart(2, '0')

/**
 * Formats a column/item value. formats: '' | number | number:N | money (= number:2) | date | date_bs |
 * datetime | badge | image (the last two are styled by the renderer; text is returned unchanged).
 */
export function formatValue(value: unknown, format: string): string {
  if (value === null || value === undefined) return ''
  const s = String(value)
  const f = (format ?? '').trim()
  if (s === '') return ''
  if (f === 'number') return formatLakh(s, 2, 0) || s
  if (f === 'money') return formatLakh(s, 2) || s
  if (f.startsWith('number:')) {
    const d = Number(f.slice(7))
    return Number.isInteger(d) && d >= 0 ? formatLakh(s, d) || s : s
  }
  if (f === 'date') return s.slice(0, 10)
  if (f === 'date_bs') {
    try { return adToBs(s) } catch { return s }
  }
  if (f === 'datetime') {
    const d = new Date(s)
    if (Number.isNaN(d.getTime())) return s
    return `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())} ${p2(d.getHours())}:${p2(d.getMinutes())}`
  }
  return s
}
