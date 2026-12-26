import { useData, type Condition, type DaySummary, type Live, type Reading } from '../lib/api.ts'
import { today } from '../lib/dates.ts'
import { clock, dateAndTime, energy, power } from '../lib/format.ts'
import { Loader, Tile } from './parts.tsx'
import { PowerChart } from './PowerChart.tsx'

const conditions: Record<Condition, { label: string; tone: string; icon: string }> = {
  producing: { label: 'Producing', tone: 'good', icon: '●' },
  idle: { label: 'Asleep, waiting for sun', tone: 'quiet', icon: '☾' },
  fault: { label: 'Inverter reports a fault', tone: 'critical', icon: '✕' },
  unreachable: { label: 'Inverter not reachable', tone: 'warning', icon: '!' },
  unknown: { label: 'Connecting to the inverter', tone: 'quiet', icon: '…' },
}

const sum = (days: DaySummary[]) => days.reduce((total, day) => total + day.energyWh, 0)

export function LiveScreen() {
  const date = today()
  const live = useData<Live>('/api/live', 15)
  const readings = useData<Reading[]>(`/api/readings?from=${date}&to=${date}`, 300)
  const year = useData<DaySummary[]>(`/api/summary?from=${date.slice(0, 4)}-01-01&to=${date}`, 300)

  return (
    <>
      <h1>Live</h1>
      <Loader state={live}>{(data) => <Now live={data} days={year.data} date={date} />}</Loader>
      <Loader state={readings}>{(data) => <PowerChart title="Power today" day={date} readings={data} />}</Loader>
    </>
  )
}

function Now({ live, days, date }: { live: Live; days: DaySummary[] | null; date: string }) {
  const { label, tone, icon } = conditions[live.condition]
  const isProducing = live.condition === 'producing'
  const isCurrent = isProducing || live.condition === 'idle'
  const stored = days?.find((day) => day.day === date)?.energyWh ?? null
  // The inverter's own counter is newer than the archive, but may still show yesterday before sunrise.
  const todayEnergy = isProducing ? Math.max(live.dayEnergyWh ?? 0, stored ?? 0) : stored
  // Keeps the longer periods in step with today.
  const ahead = (todayEnergy ?? 0) - (stored ?? 0)
  return (
    <section className="card" aria-label="Current state">
      <p className={`condition ${tone}`}>
        <span aria-hidden="true">{icon}</span> {label}
        {live.condition === 'fault' && live.errorCode !== null && ` (code ${live.errorCode})`}
      </p>
      <p className={isCurrent ? 'hero' : 'hero stale'}>{power(live.condition === 'idle' ? 0 : live.powerW)}</p>
      <p className="note">
        {isCurrent ? `Updated ${clock(live.checkedAt)}` : `Last reading ${dateAndTime(live.readingAt)}`}
      </p>
      <dl className="tiles">
        <Tile label="Today" value={energy(todayEnergy)} />
        <Tile label="This month" value={energy(days && sum(days.filter((day) => day.day.startsWith(date.slice(0, 7)))) + ahead)} />
        <Tile label="This year" value={energy(days && sum(days) + ahead)} />
        <Tile label="Inverter lifetime" value={energy(live.totalEnergyWh)} note="Since its first use" />
      </dl>
    </section>
  )
}
