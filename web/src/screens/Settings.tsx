import { useData, type Status } from '../lib/api.ts'
import { dateAndTime, shortDate } from '../lib/format.ts'
import { Loader, Tile } from './parts.tsx'
import { Prices } from './Prices.tsx'

export function SettingsScreen() {
  const status = useData<Status>('/api/status', 60)
  return (
    <>
      <h1>Settings</h1>
      <Loader state={status}>
        {(data) => (
          <section className="card">
            <h2>Data collection</h2>
            <dl className="tiles">
              <Tile label="Collecting since" value={shortDate(data.startDate)} />
              <Tile label="Newest stored reading" value={dateAndTime(data.newestReading)} />
              <Tile label="Days still to download" value={String(data.missingDays)} note={data.missingDays > 0 ? 'About 2 minutes each' : undefined} />
              <Tile
                label="Phone notifications"
                value={data.sendsAlerts ? 'On' : 'Off'}
                note={data.sendsAlerts ? 'Through Home Assistant' : 'Alerts are only listed under Events'}
              />
            </dl>
          </section>
        )}
      </Loader>
      <Prices />
    </>
  )
}
