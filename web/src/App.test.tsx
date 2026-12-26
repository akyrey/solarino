import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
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
    '/api/live': live, '/api/readings': [], '/api/summary': [], '/api/events': { inverter: [], contact: [] },
    '/api/status': { startDate: '2026-12-01', lastDownload: null, missingDays: 2 },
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
  for (const [page, heading] of [['history', 'History'], ['technical', 'Technical'], ['events', 'Events'], ['settings', 'Settings']]) {
    await open(page)
    expect(await screen.findByRole('heading', { level: 1, name: heading })).toBeInTheDocument()
    cleanup()
  }
})
