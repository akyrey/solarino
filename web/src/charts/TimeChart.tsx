import { useState, type KeyboardEvent, type PointerEvent } from 'react'
import { clock, dateAndTime } from '../lib/format.ts'
import { linePath, nearestIndex, niceTicks, position, segments } from './scale.ts'
import { useWidth } from './useWidth.ts'

export type Series = { name: string; color: string; values: (number | null)[] }

type Props = {
  label: string
  times: number[]
  start: number
  end: number
  series: Series[]
  format: (value: number | null) => string
  axisFormat: (value: number) => string
  /** Start the axis near the lowest value instead of zero, for values that never come close to zero. */
  isZoomed?: boolean
  isArea?: boolean
}

const height = 220
const margin = { top: 12, right: 8, bottom: 24, left: 52 }
const plotHeight = height - margin.top - margin.bottom
const hourMs = 3_600_000

export function TimeChart({ label, times, start, end, series, format, axisFormat, isZoomed, isArea }: Props) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [active, setActive] = useState<number | null>(null)
  const plotWidth = width - margin.left - margin.right

  const known = series.flatMap((item) => item.values.filter((value) => value !== null))
  if (known.length === 0) return <p className="empty">No readings for this day yet.</p>

  const ticks = niceTicks(isZoomed ? Math.min(...known) : 0, Math.max(...known, isZoomed ? -Infinity : 1))
  const [low, high] = [ticks[0], ticks[ticks.length - 1]]
  const x = (time: number) => margin.left + position(time, start, end, plotWidth)
  const y = (value: number) => margin.top + plotHeight - position(value, low, high, plotHeight)
  const hours = Math.round((end - start) / hourMs)
  const hourStep = width < 480 ? 6 : 3
  const hourTicks = Array.from({ length: Math.floor(hours / hourStep) + 1 }, (_, index) => start + index * hourStep * hourMs)

  const current = active === null ? null : Math.min(active, times.length - 1)
  const follow = (event: PointerEvent<SVGSVGElement>) => {
    const box = event.currentTarget.getBoundingClientRect()
    setActive(nearestIndex(times, start + ((event.clientX - box.left - margin.left) / plotWidth) * (end - start)))
  }
  const step = (event: KeyboardEvent) => {
    const change = { ArrowLeft: -1, ArrowRight: 1 }[event.key]
    if (!change) return
    event.preventDefault()
    setActive(Math.max(0, Math.min(times.length - 1, (current ?? Math.floor(times.length / 2)) + change)))
  }

  return (
    <div className="chart" ref={ref}>
      <svg
        width={width}
        height={height}
        role="img"
        aria-label={`${label}. Use the left and right arrow keys to read values.`}
        tabIndex={0}
        onPointerMove={follow}
        onPointerDown={follow}
        onPointerLeave={() => setActive(null)}
        onBlur={() => setActive(null)}
        onKeyDown={step}
      >
        {ticks.map((tick) => (
          <g key={tick}>
            <line className={tick === low ? 'baseline' : 'grid'} x1={margin.left} x2={width - margin.right} y1={y(tick)} y2={y(tick)} />
            <text className="tick" x={margin.left - 8} y={y(tick)} dy="0.32em" textAnchor="end">
              {axisFormat(tick)}
            </text>
          </g>
        ))}
        {hourTicks.map((tick, index) => (
          <text
            key={tick}
            className="tick"
            x={x(tick)}
            y={height - 6}
            textAnchor={index === 0 ? 'start' : index === hourTicks.length - 1 ? 'end' : 'middle'}
          >
            {clock(tick)}
          </text>
        ))}
        {series.map((item) => (
          <g key={item.name}>
            {segments(times, item.values, (time, value) => ({ x: x(time), y: y(value) })).map((points) => {
              const [first, last] = [points[0], points[points.length - 1]]
              if (points.length === 1) return <circle key={first.x} cx={first.x} cy={first.y} r={2} fill={item.color} />
              const line = linePath(points)
              return (
                <g key={first.x}>
                  {isArea && <path d={`${line}L${last.x},${y(low)}L${first.x},${y(low)}Z`} fill={item.color} opacity={0.1} />}
                  <path d={line} fill="none" stroke={item.color} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
                </g>
              )
            })}
          </g>
        ))}
        {current !== null && (
          <g>
            <line className="crosshair" x1={x(times[current])} x2={x(times[current])} y1={margin.top} y2={margin.top + plotHeight} />
            {series.map((item) => {
              const value = item.values[current]
              return value === null ? null : (
                <circle key={item.name} className="marker" cx={x(times[current])} cy={y(value)} r={5} fill={item.color} />
              )
            })}
          </g>
        )}
      </svg>
      {current !== null && (
        <Tooltip at={x(times[current])} width={width} title={dateAndTime(times[current])}>
          {series.map((item) => ({ name: item.name, color: item.color, value: format(item.values[current]) }))}
        </Tooltip>
      )}
    </div>
  )
}

type TooltipProps = { at: number; width: number; title: string; children: { name: string; color?: string; value: string }[] }

export function Tooltip({ at, width, title, children }: TooltipProps) {
  const side = at > width / 2 ? { right: width - at + 12 } : { left: at + 12 }
  return (
    <div className="tooltip" role="status" style={side}>
      <div className="tooltip-title">{title}</div>
      {children.map((item) => (
        <div key={item.name} className="tooltip-row">
          {item.color && <span className="line-key" style={{ background: item.color }} />}
          <strong>{item.value}</strong> {item.name}
        </div>
      ))}
    </div>
  )
}
