import { useState } from 'react'
import { ChartCard } from '../charts/ChartCard.tsx'
import { TimeChart, type Series } from '../charts/TimeChart.tsx'
import { useData, type Live, type Reading } from '../lib/api.ts'
import { addDays, startOfDay, today, type CalendarDate } from '../lib/dates.ts'
import { clock, dateAndTime, withUnit } from '../lib/format.ts'
import { Loader, Tile } from './parts.tsx'

type Measure = { title: string; unit: string; digits: number; isZoomed?: boolean; series: { name: string; field: keyof Reading }[] }

const measures: Measure[] = [
  { title: 'DC voltage', unit: 'V', digits: 0, series: [{ name: 'Input 1', field: 'dc1VoltageV' }, { name: 'Input 2', field: 'dc2VoltageV' }] },
  { title: 'DC current', unit: 'A', digits: 1, series: [{ name: 'Input 1', field: 'dc1CurrentA' }, { name: 'Input 2', field: 'dc2CurrentA' }] },
  { title: 'Inverter temperature', unit: '°C', digits: 0, series: [{ name: 'temperature', field: 'temperatureC' }] },
  { title: 'Grid voltage', unit: 'V', digits: 1, isZoomed: true, series: [{ name: 'voltage', field: 'acVoltageV' }] },
]

const colors = ['var(--series-1)', 'var(--series-2)']

export function TechnicalScreen() {
  const [day, setDay] = useState(today())
  const live = useData<Live>('/api/live', 15)
  const readings = useData<Reading[]>(`/api/readings?from=${day}&to=${day}`, 300)
  return (
    <>
      <h1>Technical</h1>
      <Loader state={live}>{(data) => <LiveValues live={data} />}</Loader>
      <div className="controls">
        <label>
          Day <input type="date" value={day} max={today()} onChange={(event) => event.target.value && setDay(event.target.value)} />
        </label>
      </div>
      <Loader state={readings}>
        {(data) => measures.map((measure) => <MeasureChart key={measure.title} measure={measure} day={day} readings={data} />)}
      </Loader>
    </>
  )
}

function LiveValues({ live }: { live: Live }) {
  return (
    <section className="card">
      <h2>Now</h2>
      <p className="note">Reading from {dateAndTime(live.readingAt)}</p>
      <dl className="tiles">
        <Tile label="Power" value={withUnit(live.powerW, 'W')} />
        <Tile label="Grid voltage" value={withUnit(live.acVoltageV, 'V', 1)} />
        <Tile label="Grid current" value={withUnit(live.acCurrentA, 'A', 1)} />
        <Tile label="Frequency" value={withUnit(live.frequencyHz, 'Hz', 2)} />
        <Tile label="DC voltage" value={withUnit(live.dcVoltageV, 'V', 1)} />
        <Tile label="DC current" value={withUnit(live.dcCurrentA, 'A', 1)} />
        <Tile label="Status code" value={String(live.statusCode ?? '–')} />
        <Tile label="Error code" value={String(live.errorCode ?? '–')} note={live.errorCode === 306 || live.errorCode === 307 ? 'Normal in low light' : undefined} />
      </dl>
    </section>
  )
}

function MeasureChart({ measure, day, readings }: { measure: Measure; day: CalendarDate; readings: Reading[] }) {
  const format = (value: number | null) => withUnit(value, measure.unit, measure.digits)
  const series: Series[] = measure.series.map((item, index) => ({
    name: item.name,
    color: colors[index],
    // While asleep, the inverter records zeros that are not measurements.
    values: readings.map((reading) => (reading.acVoltageV ? (reading[item.field] as number | null) : null)),
  }))
  return (
    <ChartCard
      title={measure.title}
      legend={series}
      columns={[{ label: 'Time' }, ...series.map((item) => ({ label: item.name, isNumber: true }))]}
      rows={readings.map((reading, index) => [clock(reading.time), ...series.map((item) => format(item.values[index]))])}
    >
      <TimeChart
        label={measure.title}
        times={readings.map((reading) => Date.parse(reading.time))}
        start={startOfDay(day)}
        end={startOfDay(addDays(day, 1))}
        series={series}
        format={format}
        axisFormat={(value) => `${value} ${measure.unit}`}
        isZoomed={measure.isZoomed}
      />
    </ChartCard>
  )
}
