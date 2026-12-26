import { useCallback, useEffect, useRef, useState } from 'react'

export type Condition = 'producing' | 'idle' | 'fault' | 'unreachable' | 'unknown'

export type Live = {
  condition: Condition
  checkedAt: string | null
  readingAt: string | null
  statusCode: number | null
  errorCode: number | null
  powerW: number | null
  acVoltageV: number | null
  acCurrentA: number | null
  frequencyHz: number | null
  dcVoltageV: number | null
  dcCurrentA: number | null
  dayEnergyWh: number | null
  totalEnergyWh: number | null
}

export type Reading = {
  time: string
  energyWh: number | null
  powerW: number | null
  dc1VoltageV: number | null
  dc1CurrentA: number | null
  dc2VoltageV: number | null
  dc2CurrentA: number | null
  acVoltageV: number | null
  acCurrentA: number | null
  temperatureC: number | null
}

export type DaySummary = {
  day: string
  energyWh: number
  peakPowerW: number | null
  momentaryPeakW: number | null
  maxTemperatureC: number | null
  recorded: boolean
}

export type Events = {
  alerts: { title: string; message: string; openedAt: string; closedAt: string | null }[]
  inverter: { time: string; kind: 'error' | 'event'; code: number; description: string }[]
  contact: { time: string; state: 'online' | 'device_error' | 'unreachable' }[]
}

export type Status = { startDate: string; lastDownload: string | null; missingDays: number; sendsAlerts: boolean }

export type Tariff = { validFrom: string; pricePerKwh: number }

type DayEnergy = { day: string; energyWh: number }

export type Report = {
  days: number
  energyWh: number
  peakPowerW: number | null
  euros: number
  unpricedDays: number
  incompleteDays: number
  best: DayEnergy | null
  worst: DayEnergy | null
  previousYearWh: number | null
  isMonthly: boolean
  rows: { start: string; energyWh: number; peakPowerW: number | null; euros: number; unpricedDays: number; incompleteDays: number }[]
}

const connectionMessage = 'The dashboard cannot be reached. Reload the page to try again or to log in.'

export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let response: Response
  try {
    response = await fetch(path, init)
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error
    // An expired login redirects to another site, which browsers report as a network error.
    throw new Error(connectionMessage, { cause: error })
  }
  const isJson = response.headers.get('Content-Type')?.startsWith('application/json') ?? false
  if (!isJson) throw new Error(connectionMessage)
  const body = (await response.json()) as { data: T; error: string | null }
  if (body.error !== null) throw new Error(body.error)
  return body.data
}

export type Loaded<T> = { data: T | null; error: string | null; reload: () => void }

/** Loads a path, again at every interval and when the page becomes visible.
 * Data stays while it is refreshed, but never outlives a change of path: it would appear under the wrong date. */
export function useData<T>(path: string, refreshSeconds?: number): Loaded<T> {
  const [state, setState] = useState<{ path: string; data: T | null; error: string | null }>({
    path,
    data: null,
    error: null,
  })
  const [version, setVersion] = useState(0)
  const reload = useCallback(() => setVersion((current) => current + 1), [])
  const controller = useRef<AbortController | null>(null)

  useEffect(() => {
    const load = async () => {
      controller.current?.abort()
      const current = new AbortController()
      controller.current = current
      try {
        const data = await request<T>(path, { signal: current.signal })
        if (!current.signal.aborted) setState({ path, data, error: null })
      } catch (error) {
        if (current.signal.aborted) return
        const message = error instanceof Error ? error.message : connectionMessage
        setState((previous) => ({ path, data: previous.path === path ? previous.data : null, error: message }))
      }
    }
    const loadIfVisible = () => {
      if (document.visibilityState === 'visible') void load()
    }
    void load()
    document.addEventListener('visibilitychange', loadIfVisible)
    const timer = refreshSeconds ? setInterval(loadIfVisible, refreshSeconds * 1000) : undefined
    return () => {
      controller.current?.abort()
      document.removeEventListener('visibilitychange', loadIfVisible)
      clearInterval(timer)
    }
  }, [path, refreshSeconds, version])

  const isCurrent = state.path === path
  return { data: isCurrent ? state.data : null, error: isCurrent ? state.error : null, reload }
}
