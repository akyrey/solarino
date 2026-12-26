import { useState } from 'react'
import { BarChart } from '../charts/BarChart.tsx'
import { ChartCard } from '../charts/ChartCard.tsx'
import { useData, type DaySummary, type Reading } from '../lib/api.ts'
import { dailyBars, monthlyBars, type Bar } from '../lib/bars.ts'
import { periodRange, shiftPeriod, today, type CalendarDate, type Period } from '../lib/dates.ts'
import { energy, longDate, monthAndYear, power, shortDate } from '../lib/format.ts'
import { Loader, Tile } from './parts.tsx'
import { PowerChart } from './PowerChart.tsx'

const periods: { value: Period; label: string }[] = [
  { value: 'day', label: 'Day' },
  { value: 'month', label: 'Month' },
  { value: 'year', label: 'Year' },
]

const titleOf = (period: Period, date: CalendarDate) =>
  ({ day: longDate, month: monthAndYear, year: (value: string) => value.slice(0, 4) })[period](date)

export function HistoryScreen() {
  const [period, setPeriod] = useState<Period>('day')
  const [date, setDate] = useState(today())
  const { from, to } = periodRange(period, date)
  const isLatest = to >= today()

  return (
    <>
      <h1>History</h1>
      <div className="controls">
        <fieldset className="segments">
          <legend className="visually-hidden">Period</legend>
          {periods.map((option) => (
            <label key={option.value}>
              <input type="radio" name="period" checked={period === option.value} onChange={() => setPeriod(option.value)} />
              {option.label}
            </label>
          ))}
        </fieldset>
        <div className="stepper">
          <button type="button" aria-label={`Previous ${period}`} onClick={() => setDate(shiftPeriod(period, date, -1))}>
            ‹
          </button>
          <input
            type="date"
            aria-label="Date"
            value={date}
            max={today()}
            onChange={(event) => event.target.value && setDate(event.target.value)}
          />
          <button type="button" aria-label={`Next ${period}`} disabled={isLatest} onClick={() => setDate(shiftPeriod(period, date, 1))}>
            ›
          </button>
        </div>
      </div>
      <h2 className="period-title">{titleOf(period, date)}</h2>
      <PeriodSummary query={`from=${from}&to=${to}`} period={period} />
      {period === 'day' && <DayPower day={date} />}
    </>
  )
}

function DayPower({ day }: { day: CalendarDate }) {
  const readings = useData<Reading[]>(`/api/readings?from=${day}&to=${day}`, 300)
  return <Loader state={readings}>{(data) => <PowerChart title="Power" day={day} readings={data} />}</Loader>
}

function PeriodSummary({ query, period }: { query: string; period: Period }) {
  const summary = useData<DaySummary[]>(`/api/summary?${query}`, 300)
  return <Loader state={summary}>{(days) => <Totals days={days} period={period} />}</Loader>
}

function Totals({ days, period }: { days: DaySummary[]; period: Period }) {
  if (days.length === 0) return <p className="empty">This period is before data collection started.</p>
  const total = days.reduce((sum, day) => sum + day.energyWh, 0)
  const best = days.reduce((top, day) => (day.energyWh > top.energyWh ? day : top))
  const peak = days.reduce<number | null>((top, day) => (day.peakPowerW === null ? top : Math.max(top ?? 0, day.peakPowerW)), null)
  const gaps = days.filter((day) => !day.recorded).length
  return (
    <>
      <dl className="tiles card">
        <Tile label="Produced" value={energy(total)} />
        <Tile label="Highest power" value={power(peak)} note="5-minute average" />
        {period !== 'day' && <Tile label="Daily average" value={energy(total / days.length)} />}
        {period !== 'day' && <Tile label="Best day" value={energy(best.energyWh)} note={shortDate(best.day)} />}
      </dl>
      {gaps > 0 && (
        <p className="note">
          {period === 'day' ? 'Readings are missing for part of this day.' : `Readings are incomplete on ${gaps} of ${days.length} days.`}
        </p>
      )}
      {period !== 'day' && <EnergyBars bars={period === 'month' ? dailyBars(days) : monthlyBars(days)} unit={period === 'month' ? 'Day' : 'Month'} />}
    </>
  )
}

function EnergyBars({ bars, unit }: { bars: Bar[]; unit: string }) {
  const title = `Energy per ${unit.toLowerCase()}`
  return (
    <ChartCard
      title={title}
      note={bars.some((bar) => bar.isIncomplete) ? 'Lighter bars have missing readings.' : undefined}
      columns={[{ label: unit }, { label: 'Energy', isNumber: true }, { label: 'Readings' }]}
      rows={bars.map((bar) => [bar.title, energy(bar.value), bar.isIncomplete ? 'Incomplete' : 'Complete'])}
    >
      <BarChart label={title} bars={bars} format={energy} axisFormat={(value) => `${value / 1000}${value === 0 ? '' : ' kWh'}`} />
    </ChartCard>
  )
}

