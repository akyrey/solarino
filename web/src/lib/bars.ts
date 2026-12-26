import type { DaySummary } from './api.ts'
import { monthAndYear, shortDate, shortMonth } from './format.ts'

export type Bar = { key: string; label: string; title: string; value: number; isIncomplete: boolean }

export const dailyBars = (days: DaySummary[]): Bar[] =>
  days.map((day) => ({
    key: day.day,
    label: String(Number(day.day.slice(8))),
    title: shortDate(day.day),
    value: day.energyWh,
    isIncomplete: !day.recorded,
  }))

export function monthlyBars(days: DaySummary[]): Bar[] {
  const months = [...new Set(days.map((day) => day.day.slice(0, 7)))]
  return months.map((month) => {
    const inMonth = days.filter((day) => day.day.startsWith(month))
    return {
      key: month,
      label: shortMonth(month),
      title: monthAndYear(month),
      value: inMonth.reduce((sum, day) => sum + day.energyWh, 0),
      isIncomplete: inMonth.some((day) => !day.recorded),
    }
  })
}
