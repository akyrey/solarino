import { DataTable } from '../charts/ChartCard.tsx'
import { useData, type Events } from '../lib/api.ts'
import { addDays, today } from '../lib/dates.ts'
import { dateAndTime } from '../lib/format.ts'
import { Loader } from './parts.tsx'

const daysShown = 365

const contactLabels: Record<Events['contact'][number]['state'], string> = {
  online: 'Answering again',
  device_error: 'Monitoring card answers, inverter does not',
  unreachable: 'Not reachable',
}

export function EventsScreen() {
  const events = useData<Events>(`/api/events?from=${addDays(today(), 1 - daysShown)}&to=${today()}`, 300)
  return (
    <>
      <h1>Events</h1>
      <p className="note">The last 12 months, newest first.</p>
      <Loader state={events}>
        {(data) => (
          <>
            <section className="card">
              <h2>Alerts</h2>
              {data.alerts.length === 0 ? (
                <p className="empty">None so far.</p>
              ) : (
                <ul className="alerts">
                  {data.alerts.map((alert) => (
                    <li key={`${alert.openedAt} ${alert.title}`}>
                      <h3>{alert.title}</h3>
                      <p>{alert.message}</p>
                      <p className="note">
                        {dateAndTime(alert.openedAt)} – {alert.closedAt ? dateAndTime(alert.closedAt) : <strong>⚠ Still open</strong>}
                      </p>
                    </li>
                  ))}
                </ul>
              )}
            </section>
            <section className="card">
              <h2>Inverter errors and events</h2>
              {data.inverter.length === 0 ? (
                <p className="empty">None recorded. The inverter is working normally.</p>
              ) : (
                <DataTable
                  label="Inverter errors and events"
                  columns={[{ label: 'Time' }, { label: 'Type' }, { label: 'Code', isNumber: true }, { label: 'Description' }]}
                  rows={data.inverter.map((event) => [
                    dateAndTime(event.time),
                    event.kind === 'error' ? '✕ Error' : 'Event',
                    String(event.code),
                    event.description || '–',
                  ])}
                />
              )}
            </section>
            <section className="card">
              <h2>Contact with the inverter</h2>
              {data.contact.length === 0 ? (
                <p className="empty">No interruptions recorded.</p>
              ) : (
                <DataTable
                  label="Contact with the inverter"
                  columns={[{ label: 'Time' }, { label: 'Change' }]}
                  rows={data.contact.map((change) => [dateAndTime(change.time), contactLabels[change.state]])}
                />
              )}
            </section>
          </>
        )}
      </Loader>
    </>
  )
}
