import { useSyncExternalStore } from 'react'

/** Calendar dates are plain "YYYY-MM-DD" text, so the viewer's own time zone never shifts them. */
export type CalendarDate = string

export const timeZone = 'Europe/Rome'

const isoFormat = new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' })

export const dateOf = (moment: Date): CalendarDate => isoFormat.format(moment)
export const today = (): CalendarDate => dateOf(new Date())

const subscribeToReturn = (notify: () => void) => {
  document.addEventListener('visibilitychange', notify)
  return () => document.removeEventListener('visibilitychange', notify)
}

/** Today's date, also after the page was left open overnight. */
export const useToday = (): CalendarDate => useSyncExternalStore(subscribeToReturn, today)

const toUtc = (date: CalendarDate) => new Date(`${date}T00:00:00Z`)
const fromUtc = (moment: Date): CalendarDate => moment.toISOString().slice(0, 10)

export function addDays(date: CalendarDate, days: number): CalendarDate {
  const moment = toUtc(date)
  return fromUtc(new Date(Date.UTC(moment.getUTCFullYear(), moment.getUTCMonth(), moment.getUTCDate() + days)))
}

/** Adds months to the first day of the date's month. */
export function addMonths(date: CalendarDate, months: number): CalendarDate {
  const moment = toUtc(date)
  return fromUtc(new Date(Date.UTC(moment.getUTCFullYear(), moment.getUTCMonth() + months, 1)))
}

export type Period = 'day' | 'month' | 'year'

export function periodRange(period: Period, date: CalendarDate): { from: CalendarDate; to: CalendarDate } {
  if (period === 'day') return { from: date, to: date }
  if (period === 'month') return { from: addMonths(date, 0), to: addDays(addMonths(date, 1), -1) }
  const year = date.slice(0, 4)
  return { from: `${year}-01-01`, to: `${year}-12-31` }
}

export function shiftPeriod(period: Period, date: CalendarDate, step: number): CalendarDate {
  if (period === 'day') return addDays(date, step)
  return addMonths(period === 'month' ? date : `${date.slice(0, 4)}-01-01`, period === 'month' ? step : step * 12)
}

/** The moment a local day starts. Italy is one or two hours ahead of UTC. */
export function startOfDay(date: CalendarDate): number {
  const utc = toUtc(date).getTime()
  const candidates = [2, 1].map((hours) => utc - hours * 3_600_000)
  return candidates.find((moment) => hourFormat.format(moment) === '00' && dateOf(new Date(moment)) === date) ?? utc
}

const hourFormat = new Intl.DateTimeFormat('en-GB', { timeZone, hour: '2-digit', hourCycle: 'h23' })
