import { useState, type FormEvent } from 'react'
import { DataTable } from '../charts/ChartCard.tsx'
import { request, useData, type Tariff } from '../lib/api.ts'
import { today } from '../lib/dates.ts'
import { pricePerKwh, shortDate } from '../lib/format.ts'
import { Loader } from './parts.tsx'

export function Prices() {
  const tariffs = useData<Tariff[]>('/api/tariffs')
  const [problem, setProblem] = useState<string | null>(null)

  const change = async (path: string, init: RequestInit) => {
    setProblem(null)
    try {
      await request(path, init)
      tariffs.reload()
      return true
    } catch (error) {
      setProblem(error instanceof Error ? error.message : 'The price was not saved.')
      return false
    }
  }
  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const form = event.currentTarget
    const values = new FormData(form)
    const body = JSON.stringify({ pricePerKwh: Number(values.get('price')) })
    const isSaved = await change(`/api/tariffs/${values.get('validFrom')}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body,
    })
    if (isSaved) form.reset()
  }
  const remove = (tariff: Tariff) => {
    const isConfirmed = window.confirm(`Delete the price from ${shortDate(tariff.validFrom)}? Reports will change.`)
    if (isConfirmed) void change(`/api/tariffs/${tariff.validFrom}`, { method: 'DELETE' })
  }

  return (
    <section className="card">
      <h2>Price per kWh</h2>
      <p className="note">Each price applies from its start date until the next one, so older reports stay correct.</p>
      {problem && (
        <p className="problem" role="alert">
          {problem}
        </p>
      )}
      <Loader state={tariffs}>
        {(data) =>
          data.length === 0 ? (
            <p className="empty">No price set. Reports show no earnings.</p>
          ) : (
            <DataTable
              label="Prices"
              columns={[{ label: 'From' }, { label: 'Price', isNumber: true }, { label: 'Change', isNumber: true }]}
              rows={data.map((tariff) => [
                shortDate(tariff.validFrom),
                pricePerKwh(tariff.pricePerKwh),
                <button key="delete" type="button" aria-label={`Delete price from ${shortDate(tariff.validFrom)}`} onClick={() => remove(tariff)}>
                  Delete
                </button>,
              ])}
            />
          )
        }
      </Loader>
      <form className="controls" onSubmit={(event) => void save(event)}>
        <label>
          From
          <input name="validFrom" type="date" required defaultValue={today()} />
        </label>
        <label>
          Euros per kWh
          <input name="price" type="number" inputMode="decimal" required min="0.0001" max="10" step="0.0001" />
        </label>
        <button type="submit">Save price</button>
      </form>
    </section>
  )
}
