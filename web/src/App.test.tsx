import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import App from './App.tsx'
import type { Live } from './lib/api.ts'

const live: Live = {
  condition: 'producing', checkedAt: '2026-12-26T11:00:00Z', readingAt: '2026-12-26T11:00:00Z', statusCode: 7, errorCode: 0,
  powerW: 1500, acVoltageV: 230, acCurrentA: 6.5, frequencyHz: 50, dcVoltageV: 340, dcCurrentA: 4, dayEnergyWh: 3557, totalEnergyWh: 12_345_678,
}

let answers: Record<string, unknown>

beforeEach(() => {
  window.location.hash = ''
  vi.stubGlobal('scrollTo', vi.fn())
  answers = {
    '/api/live': live, '/api/readings': [], '/api/summary': [], '/api/events': { alerts: [], inverter: [], contact: [] },
    '/api/tariffs': [{ validFrom: '2026-12-01', pricePerKwh: 0.25 }],
    '/api/reports': { days: 0, rows: [] },
    '/api/status': { startDate: '2026-12-01', newestReading: null, missingDays: 2, sendsAlerts: false },
  }
  vi.stubGlobal('fetch', vi.fn(async (path: string) => {
    const data = answers[path.split('?')[0]]
    if (data instanceof Error) throw data
    return Response.json({ data, error: null })
  }))
})
afterEach(() => vi.unstubAllGlobals())

const open = async (page: string) => {
  render(<App />)
  await act(async () => {
    window.location.hash = page
    window.dispatchEvent(new HashChangeEvent('hashchange'))
  })
}

test('shows the present power and marks the current page', async () => {
  render(<App />)

  expect(await screen.findByText('1.50 kW')).toBeInTheDocument()
  expect(screen.getByText('Producing')).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Live' })).toHaveAttribute('aria-current', 'page')
})

test('tells asleep from unreachable', async () => {
  answers['/api/live'] = { ...live, condition: 'idle', powerW: null, errorCode: 306 }
  const { unmount } = render(<App />)
  expect(await screen.findByText('Asleep, waiting for sun')).toBeInTheDocument()
  expect(screen.getByText('0 W')).toBeInTheDocument()
  unmount()

  answers['/api/live'] = { ...live, condition: 'unreachable' }
  render(<App />)
  expect(await screen.findByText('Inverter not reachable')).toBeInTheDocument()
  expect(screen.getByText(/^Last reading 26\/12\/2026/)).toBeInTheDocument()
})

test('today never exceeds this month and this year', async () => {
  const day = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Rome' }).format()
  answers['/api/live'] = { ...live, dayEnergyWh: 4000 }
  answers['/api/summary'] = [{ day, energyWh: 3200, peakPowerW: null, momentaryPeakW: null, maxTemperatureC: null, recorded: true }]
  render(<App />)

  expect(await screen.findAllByText('4.00 kWh')).toHaveLength(3)
})

test('a chart that starts empty is measured once data arrives', async () => {
  const observe = vi.fn()
  vi.stubGlobal('ResizeObserver', class { observe = observe; disconnect = vi.fn() })
  render(<App />)
  expect(await screen.findByText('No readings for this day yet.')).toBeInTheDocument()

  const time = new Date().toISOString()
  answers['/api/readings'] = [{ time, powerW: 900 }]
  await act(async () => document.dispatchEvent(new Event('visibilitychange')))

  await waitFor(() => expect(observe).toHaveBeenCalled())
})

test('keeps the chosen report period', async () => {
  await open('reports')
  fireEvent.change(await screen.findByLabelText('Period'), { target: { value: 'This year' } })
  expect(screen.getByLabelText('Period')).toHaveValue('This year')

  fireEvent.change(screen.getByLabelText('From'), { target: { value: '2026-12-24' } })
  expect(screen.getByLabelText('Period')).toHaveDisplayValue('Custom')
})

test('names the code of a fault', async () => {
  answers['/api/live'] = { ...live, condition: 'fault', errorCode: 482 }
  render(<App />)

  expect(await screen.findByText(/code 482/)).toBeInTheDocument()
})

test('explains lost connections and offers a reload', async () => {
  answers['/api/live'] = new TypeError('Failed to fetch')
  render(<App />)

  expect(await screen.findByRole('alert')).toHaveTextContent('Reload the page to try again or to log in')
})

test('shows errors from the server', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({ data: null, error: 'This period is too long.' }, { status: 400 })))
  await open('status')

  await waitFor(() => expect(screen.getAllByRole('alert')[0]).toHaveTextContent('This period is too long.'))
})

test('opens every page', async () => {
  for (const [page, heading] of [['history', 'History'], ['technical', 'Technical'], ['events', 'Events'], ['reports', 'Reports'], ['settings', 'Settings']]) {
    await open(page)
    expect(await screen.findByRole('heading', { level: 1, name: heading })).toBeInTheDocument()
    cleanup()
  }
})

test('lists open and solved alerts', async () => {
  const alert = { title: 'Inverter very hot', message: 'Check the air flow.', openedAt: '2026-12-26T11:00:00Z' }
  answers['/api/events'] = {
    alerts: [{ ...alert, closedAt: null }, { ...alert, closedAt: '2026-12-26T12:00:00Z' }], inverter: [], contact: [],
  }
  await open('events')

  expect(await screen.findAllByText('Inverter very hot')).toHaveLength(2)
  expect(screen.getAllByText('⚠ Still open')).toHaveLength(1)
})

test('a report shows earnings, last year and missing prices', async () => {
  answers['/api/reports'] = {
    days: 2, energyWh: 11_000, peakPowerW: 2000, euros: 4.2, unpricedDays: 1, incompleteDays: 0, best: null, worst: null,
    yearChange: 0.1, isMonthly: false,
    rows: [
      { start: '2026-11-30', energyWh: 1000, peakPowerW: null, euros: 0, unpricedDays: 1, incompleteDays: 0 },
      { start: '2026-12-01', energyWh: 10_000, peakPowerW: 2000, euros: 4.2, unpricedDays: 0, incompleteDays: 0 },
    ],
  }
  await open('reports')

  expect(await screen.findByText('+10% against the same days last year')).toBeInTheDocument()
  expect(screen.getAllByText('€4.20')).toHaveLength(2)
  expect(screen.getByText('No price set')).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Download PDF' })).toHaveAttribute('href', expect.stringMatching(/^\/api\/reports\.pdf\?from=/))
})

test('saves a new price and shows why one was refused', async () => {
  await open('settings')
  fireEvent.change(await screen.findByLabelText('From'), { target: { value: '2027-05-01' } })
  fireEvent.change(screen.getByLabelText('Euros per kWh'), { target: { value: '0.387' } })
  fireEvent.click(screen.getByRole('button', { name: 'Save price' }))

  await waitFor(() =>
    expect(fetch).toHaveBeenCalledWith('/api/tariffs/2027-05-01', expect.objectContaining({ method: 'PUT', body: '{"pricePerKwh":0.387}' })),
  )

  vi.mocked(fetch).mockResolvedValueOnce(Response.json({ data: null, error: 'Enter a price above 0.' }, { status: 400 }))
  fireEvent.change(screen.getByLabelText('Euros per kWh'), { target: { value: '1' } })
  fireEvent.click(screen.getByRole('button', { name: 'Save price' }))
  expect(await screen.findByText('Enter a price above 0.')).toBeInTheDocument()
})
