import { useState } from 'react'
import type { Bar } from '../lib/bars.ts'
import { niceTicks, position } from './scale.ts'
import { Tooltip } from './TimeChart.tsx'
import { useWidth } from './useWidth.ts'

type Props = { label: string; bars: Bar[]; format: (value: number) => string; axisFormat: (value: number) => string }

const height = 240
const margin = { top: 12, right: 8, bottom: 24, left: 52 }
const plotHeight = height - margin.top - margin.bottom
const maxBarWidth = 24
const gap = 2
const labelWidth = 34
// Without this, empty periods would get an axis with absurdly small steps.
const minTopWh = 1000

export function BarChart({ label, bars, format, axisFormat }: Props) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [active, setActive] = useState<string | null>(null)
  if (bars.length === 0) return <p className="empty">Nothing was recorded in this period.</p>

  const slot = (width - margin.left - margin.right) / bars.length
  const barWidth = Math.max(1, Math.min(maxBarWidth, slot - gap))
  const ticks = niceTicks(0, Math.max(...bars.map((bar) => bar.value), minTopWh))
  const high = ticks[ticks.length - 1]
  const y = (value: number) => margin.top + plotHeight - position(value, 0, high, plotHeight)
  const labelEvery = Math.ceil(labelWidth / slot)
  const centre = (index: number) => margin.left + slot * (index + 0.5)
  const activeIndex = bars.findIndex((bar) => bar.key === active)
  const activeBar = bars[activeIndex]

  return (
    <div className="chart" ref={ref}>
      <svg width={width} height={height} role="group" aria-label={label} onPointerLeave={() => setActive(null)}>
        {ticks.map((tick) => (
          <g key={tick} aria-hidden="true">
            <line className={tick === 0 ? 'baseline' : 'grid'} x1={margin.left} x2={width - margin.right} y1={y(tick)} y2={y(tick)} />
            <text className="tick" x={margin.left - 8} y={y(tick)} dy="0.32em" textAnchor="end">
              {axisFormat(tick)}
            </text>
          </g>
        ))}
        {bars.map((bar, index) => (
          <g
            key={bar.key}
            role="img"
            tabIndex={0}
            aria-label={`${bar.title}: ${format(bar.value)}${bar.isIncomplete ? ', incomplete' : ''}`}
            className={bar.key === active ? 'bar active' : 'bar'}
            onPointerEnter={() => setActive(bar.key)}
            onPointerDown={() => setActive(bar.key)}
            onFocus={() => setActive(bar.key)}
            onBlur={() => setActive(null)}
          >
            <rect x={margin.left + slot * index} y={margin.top} width={slot} height={plotHeight} fill="transparent" />
            <path d={roundedBar(centre(index) - barWidth / 2, y(bar.value), barWidth, y(0))} className={bar.isIncomplete ? 'incomplete' : undefined} />
            {index % labelEvery === 0 && (
              <text className="tick" aria-hidden="true" x={centre(index)} y={height - 6} textAnchor="middle">
                {bar.label}
              </text>
            )}
          </g>
        ))}
      </svg>
      {activeBar && (
        <Tooltip at={centre(activeIndex)} width={width} title={activeBar.title}>
          {[{ name: activeBar.isIncomplete ? '(incomplete)' : '', value: format(activeBar.value) }]}
        </Tooltip>
      )}
    </div>
  )
}

/** A column with rounded top corners that stands square on the baseline. */
function roundedBar(x: number, top: number, width: number, bottom: number): string {
  const radius = Math.min(4, width / 2, bottom - top)
  return (
    `M${x},${bottom}V${top + radius}Q${x},${top} ${x + radius},${top}` +
    `H${x + width - radius}Q${x + width},${top} ${x + width},${top + radius}V${bottom}Z`
  )
}
