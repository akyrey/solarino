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
              <Tile label="Last download" value={dateAndTime(data.lastDownload)} />
              <Tile label="Days still to download" value={String(data.missingDays)} note={data.missingDays > 0 ? 'About 2 minutes each' : undefined} />
            </dl>
          </section>
        )}
      </Loader>
      <Prices />
    </>
  )
}
