import { describe, expect, test } from 'vitest'
import { linePath, nearestIndex, niceTicks, segments } from '../charts/scale.ts'
import { dailyBars, monthlyBars } from './bars.ts'
import { addDays, addMonths, dateOf, periodRange, shiftPeriod, startOfDay } from './dates.ts'
import { clock, dateAndTime, energy, euros, pricePerKwh, power, shortDate, withUnit } from './format.ts'

describe('dates', () => {
  test('uses the Italian calendar date, whatever the time zone of the viewer', () => {
    expect(dateOf(new Date('2026-12-25T22:59:00Z'))).toBe('2026-12-25')
    expect(dateOf(new Date('2026-12-25T23:01:00Z'))).toBe('2026-12-26')
    expect(dateOf(new Date('2026-06-25T22:01:00Z'))).toBe('2026-06-26')
  })

  test('steps across months, years and leap days', () => {
    expect(addDays('2028-02-28', 1)).toBe('2028-02-29')
    expect(addDays('2026-01-01', -1)).toBe('2025-12-31')
    expect(addMonths('2026-12-31', 1)).toBe('2027-01-01')
  })

  test('covers whole periods', () => {
    expect(periodRange('month', '2027-02-10')).toEqual({ from: '2027-02-01', to: '2027-02-28' })
    expect(periodRange('year', '2027-02-10')).toEqual({ from: '2027-01-01', to: '2027-12-31' })
    expect(shiftPeriod('month', '2027-01-31', -1)).toBe('2026-12-01')
    expect(shiftPeriod('year', '2027-05-31', 1)).toBe('2028-01-01')
  })

  test('finds local midnight, also when the clock changes', () => {
    const hours = (day: string) => (startOfDay(addDays(day, 1)) - startOfDay(day)) / 3_600_000
    expect(new Date(startOfDay('2026-12-25')).toISOString()).toBe('2026-12-24T23:00:00.000Z')
    expect(new Date(startOfDay('2026-07-01')).toISOString()).toBe('2026-06-30T22:00:00.000Z')
    expect([hours('2027-03-28'), hours('2027-10-31'), hours('2027-06-01')]).toEqual([23, 25, 24])
  })
})

describe('format', () => {
  test('chooses readable energy and power units', () => {
    expect(energy(785)).toBe('0.79 kWh')
    expect(energy(123_456)).toBe('123.5 kWh')
    expect(energy(5_234_000)).toBe('5,234 kWh')
    expect(energy(12_345_678)).toBe('12.3 MWh')
    expect(power(45)).toBe('45 W')
    expect(power(1946)).toBe('1.95 kW')
  })

  test('shows missing values as missing, not zero', () => {
    expect([energy(null), power(null), withUnit(undefined, 'V'), clock(null)]).toEqual(['–', '–', '–', '–'])
    expect(withUnit(0, 'V')).toBe('0 V')
  })

  test('shows amounts in euros', () => {
    expect([euros(1234.5), pricePerKwh(0.25), pricePerKwh(0.3875)]).toEqual(['€1,234.50', '€0.25', '€0.3875'])
  })

  test('uses Italian dates and time', () => {
    expect(shortDate('2026-12-05')).toBe('05/12/2026')
    expect(dateAndTime('2026-12-05T11:30:00Z')).toBe('05/12/2026, 12:30')
  })
})

describe('chart scale', () => {
  test('makes round ticks that cover the values', () => {
    expect(niceTicks(0, 1946)).toEqual([0, 500, 1000, 1500, 2000])
    expect(niceTicks(228.3, 238.4)).toEqual([225, 230, 235, 240])
    expect(niceTicks(0, 0).length).toBeGreaterThan(1)
    expect(niceTicks(5, 5).length).toBeGreaterThan(1)
  })

  test('finds the nearest point', () => {
    expect(nearestIndex([0, 10, 20], 14)).toBe(1)
    expect(nearestIndex([0, 10, 20], 99)).toBe(2)
  })

  test('breaks the line where values are missing', () => {
    const minutes = [0, 5, 10, 15, 60, 65].map((minute) => minute * 60_000)
    const parts = segments(minutes, [1, null, 3, 4, 5, 6], (time, value) => ({ x: time / 60_000, y: value }))
    expect(parts.map(linePath)).toEqual(['M0.0,1.0', 'M10.0,3.0L15.0,4.0', 'M60.0,5.0L65.0,6.0'])
  })
})

test('groups days into months and keeps gaps visible', () => {
  const day = (date: string, energyWh: number, recorded = true) => ({
    day: date, energyWh, recorded, peakPowerW: null, momentaryPeakW: null, maxTemperatureC: null,
  })
  const days = [day('2026-11-30', 100), day('2026-12-01', 200), day('2026-12-02', 300, false)]

  expect(dailyBars(days).map((bar) => bar.label)).toEqual(['30', '1', '2'])
  expect(monthlyBars(days).map(({ key, value, isIncomplete }) => [key, value, isIncomplete])).toEqual([
    ['2026-11', 100, false],
    ['2026-12', 500, true],
  ])
})
