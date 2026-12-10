import NepaliDate from 'nepali-date-converter'

// Dates are stored as AD (YYYY-MM-DD); BS is display/picker only.
const pad = (n: number, w = 2) => String(n).padStart(w, '0')

export const BS_MONTHS = ['Baisakh', 'Jestha', 'Ashadh', 'Shrawan', 'Bhadra', 'Ashwin', 'Kartik', 'Mangsir', 'Poush', 'Magh', 'Falgun', 'Chaitra']

function parts(s: string): [number, number, number] {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(s)
  if (!m) throw new Error(`bad date: ${s}`)
  return [Number(m[1]), Number(m[2]), Number(m[3])]
}

/** 'YYYY-MM-DD[...]' AD -> 'YYYY-MM-DD' BS. */
export function adToBs(iso: string): string {
  const [y, m, d] = parts(iso)
  const n = NepaliDate.fromAD(new Date(y, m - 1, d))
  return `${pad(n.getYear(), 4)}-${pad(n.getMonth() + 1)}-${pad(n.getDate())}`
}

/** 'YYYY-MM-DD' BS -> 'YYYY-MM-DD' AD. */
export function bsToAd(bs: string): string {
  const [y, m, d] = parts(bs)
  const j = new NepaliDate(y, m - 1, d).toJsDate()
  return `${pad(j.getFullYear(), 4)}-${pad(j.getMonth() + 1)}-${pad(j.getDate())}`
}

const dayNo = (y: number, m: number): number => {
  const j = new NepaliDate(y, m, 1).toJsDate()
  return Math.round(Date.UTC(j.getFullYear(), j.getMonth(), j.getDate()) / 86400000)
}

/** Days in a BS month (month is 0-based). */
export function bsMonthDays(year: number, month: number): number {
  const [ny, nm] = month === 11 ? [year + 1, 0] : [year, month + 1]
  return dayNo(ny, nm) - dayNo(year, month)
}

/** Weekday (0=Sunday) of the first day of a BS month (month is 0-based). */
export function bsMonthStartWeekday(year: number, month: number): number {
  return new NepaliDate(year, month, 1).toJsDate().getDay()
}

/** Today as [year, month0, day] in BS. */
export function bsToday(): [number, number, number] {
  const n = NepaliDate.fromAD(new Date())
  return [n.getYear(), n.getMonth(), n.getDate()]
}
