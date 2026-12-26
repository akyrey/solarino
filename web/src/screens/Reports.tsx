import { useState } from 'react'
import { BarChart } from '../charts/BarChart.tsx'
import { ChartCard } from '../charts/ChartCard.tsx'
import { useData, type Report } from '../lib/api.ts'
import { addDays, addMonths, periodRange, today } from '../lib/dates.ts'
import { energy, energyTick, euros, monthAndYear, power, shortDate, shortMonth } from '../lib/format.ts'
import { Loader, Tile } from './parts.tsx'

const presets = {
  'This month': () => ({ from: addMonths(today(), 0), to: today() }),
  'Last month': () => periodRange('month', addMonths(today(), -1)),
  'This year': () => ({ from: periodRange('year', today()).from, to: today() }),
  'Last year': () => periodRange('year', addDays(periodRange('year', today()).from, -1)),
}
type Preset = keyof typeof presets
const presetNames = Object.keys(presets) as Preset[]

export function ReportsScreen() {
  const [range, setRange] = useState(presets['This month'])
  const query = `from=${range.from}&to=${range.to}`
  const matching = presetNames.find((name) => presets[name]().from === range.from && presets[name]().to === range.to)
  const change = (field: 'from' | 'to') => (event: { target: { value: string } }) =>
    event.target.value && setRange({ ...range, [field]: event.target.value })

  return (
    <>
      <h1>Reports</h1>
      <div className="controls">
        <label>
          Period
          <select value={matching ?? ''} onChange={(event) => setRange(presets[event.target.value as Preset]())}>
            {!matching && <option value="">Custom</option>}
            {presetNames.map((name) => (
              <option key={name}>{name}</option>
            ))}
          </select>
        </label>
        <label>
          From
          <input type="date" value={range.from} max={today()} onChange={change('from')} />
        </label>
        <label>
          To
          <input type="date" value={range.to} onChange={change('to')} />
        </label>
      </div>
      <ReportView query={query} />
    </>
  )
}

function ReportView({ query }: { query: string }) {
  const report = useData<Report>(`/api/reports?${query}`)
  return <Loader state={report}>{(data) => <Summary report={data} query={query} />}</Loader>
}

function Summary({ report, query }: { report: Report; query: string }) {
  if (report.days === 0) return <p className="empty">Nothing was collected in this period.</p>
  const unit = report.isMonthly ? 'Month' : 'Day'
  const nameOf = report.isMonthly ? monthAndYear : shortDate
  const labelOf = (date: string) => (report.isMonthly ? shortMonth(date) : String(Number(date.slice(8))))
  const earned = (row: { euros: number; unpricedDays: number }) => (row.euros === 0 && row.unpricedDays > 0 ? 'No price set' : euros(row.euros))
  return (
    <>
      <section className="card" aria-label="Summary">
        <dl className="tiles">
          <Tile label="Produced" value={energy(report.energyWh)} note={comparison(report)} />
          <Tile label="Estimated earnings" value={earned(report)} />
          <Tile label="Daily average" value={energy(report.energyWh / report.days)} />
          <Tile label="Highest power" value={power(report.peakPowerW)} note="5-minute average" />
          {report.best && <Tile label="Best day" value={energy(report.best.energyWh)} note={shortDate(report.best.day)} />}
          {report.worst && <Tile label="Weakest day" value={energy(report.worst.energyWh)} note={shortDate(report.worst.day)} />}
        </dl>
        <p className="note">
          Earnings are estimates from the inverter&rsquo;s own measurements. Official payments use the certified meter.
          {report.unpricedDays > 0 && ` No price is set for ${report.unpricedDays} days, so they are not included.`}
          {report.incompleteDays > 0 && ` Readings are incomplete on ${report.incompleteDays} of ${report.days} days.`}
        </p>
        <div className="controls">
          <a className="button" href={`/api/reports.pdf?${query}`} download>
            Download PDF
          </a>
          <a className="button" href={`/api/reports.csv?${query}`} download>
            Download CSV
          </a>
        </div>
      </section>
      <ChartCard
        title={`Energy per ${unit.toLowerCase()}`}
        note={report.incompleteDays > 0 ? 'Lighter bars have missing readings.' : undefined}
        columns={[{ label: unit }, { label: 'Energy', isNumber: true }, { label: 'Highest power', isNumber: true }, { label: 'Est. earnings', isNumber: true }]}
        rows={report.rows.map((row) => [nameOf(row.start), energy(row.energyWh), power(row.peakPowerW), earned(row)])}
      >
        <BarChart
          label={`Energy per ${unit.toLowerCase()}`}
          bars={report.rows.map((row) => ({
            key: row.start,
            label: labelOf(row.start),
            title: nameOf(row.start),
            value: row.energyWh,
            isIncomplete: row.incompleteDays > 0,
          }))}
          format={energy}
          axisFormat={energyTick}
        />
      </ChartCard>
    </>
  )
}

function comparison({ energyWh, previousYearWh }: Report): string | undefined {
  if (!previousYearWh) return undefined
  const change = Math.round((energyWh / previousYearWh - 1) * 100)
  return `${change < 0 ? '−' : '+'}${Math.abs(change)}% against the same days last year`
}
