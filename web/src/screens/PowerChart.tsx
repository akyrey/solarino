import { ChartCard } from '../charts/ChartCard.tsx'
import { TimeChart } from '../charts/TimeChart.tsx'
import type { Reading } from '../lib/api.ts'
import { addDays, startOfDay, type CalendarDate } from '../lib/dates.ts'
import { clock, power, withUnit } from '../lib/format.ts'

export function PowerChart({ title, day, readings }: { title: string; day: CalendarDate; readings: Reading[] }) {
  const values = readings.map((reading) => reading.powerW)
  return (
    <ChartCard
      title={title}
      columns={[{ label: 'Time' }, { label: 'Power', isNumber: true }]}
      rows={readings.map((reading) => [clock(reading.time), withUnit(reading.powerW, 'W')])}
    >
      <TimeChart
        label={title}
        times={readings.map((reading) => Date.parse(reading.time))}
        start={startOfDay(day)}
        end={startOfDay(addDays(day, 1))}
        series={[{ name: 'power', color: 'var(--series-1)', values }]}
        format={power}
        axisFormat={(value) => `${value / 1000} kW`}
        isArea
      />
    </ChartCard>
  )
}
