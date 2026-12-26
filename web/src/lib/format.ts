import { timeZone, type CalendarDate } from './dates.ts'

const locale = 'en-GB'
export const missing = '–'

const number = (value: number, digits: number) =>
  new Intl.NumberFormat(locale, { minimumFractionDigits: digits, maximumFractionDigits: digits }).format(value)

export const withUnit = (value: number | null | undefined, unit: string, digits = 0) =>
  value === null || value === undefined ? missing : `${number(value, digits)} ${unit}`

export function energy(wattHours: number | null | undefined): string {
  if (wattHours === null || wattHours === undefined) return missing
  const kilowattHours = wattHours / 1000
  if (kilowattHours >= 10_000) return `${number(kilowattHours / 1000, 1)} MWh`
  return `${number(kilowattHours, kilowattHours >= 1000 ? 0 : kilowattHours >= 100 ? 1 : 2)} kWh`
}

export const power = (watts: number | null | undefined) =>
  watts !== null && watts !== undefined && watts >= 1000 ? `${number(watts / 1000, 2)} kW` : withUnit(watts, 'W')

/** Axis labels for energy, given in watt-hours. */
export const energyTick = (wattHours: number) => (wattHours === 0 ? '0' : `${wattHours / 1000} kWh`)

const currency = (digits: number) => new Intl.NumberFormat(locale, { style: 'currency', currency: 'EUR', maximumFractionDigits: digits })
const [amount, price] = [currency(2), currency(4)]
export const euros = (value: number) => amount.format(value)
export const pricePerKwh = (value: number) => price.format(value)

const moment = (options: Intl.DateTimeFormatOptions) => {
  const format = new Intl.DateTimeFormat(locale, { timeZone, ...options })
  return (value: string | number | null) => (value === null ? missing : format.format(new Date(value)))
}
export const clock = moment({ hour: '2-digit', minute: '2-digit' })
export const dateAndTime = moment({ day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' })

const calendar = (options: Intl.DateTimeFormatOptions) => {
  const format = new Intl.DateTimeFormat(locale, { timeZone: 'UTC', ...options })
  return (date: CalendarDate) => format.format(new Date(`${date.length === 7 ? `${date}-01` : date}T00:00:00Z`))
}
export const shortDate = calendar({ day: '2-digit', month: '2-digit', year: 'numeric' })
export const longDate = calendar({ weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })
export const monthAndYear = calendar({ month: 'long', year: 'numeric' })
export const shortMonth = calendar({ month: 'short' })
