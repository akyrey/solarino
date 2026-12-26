import { useEffect, useState, type ComponentType } from 'react'
import { EventsScreen } from './screens/Events.tsx'
import { HistoryScreen } from './screens/History.tsx'
import { LiveScreen } from './screens/Live.tsx'
import { ReportsScreen } from './screens/Reports.tsx'
import { SettingsScreen } from './screens/Settings.tsx'
import { TechnicalScreen } from './screens/Technical.tsx'

type Page = { id: string; label: string; icon: string; Screen: ComponentType }

const pages: Page[] = [
  { id: 'live', label: 'Live', icon: 'M13 2 4 14h7l-1 8 9-12h-7z', Screen: LiveScreen },
  { id: 'history', label: 'History', icon: 'M4 21V11M10 21V4M16 21v-7M22 21H2', Screen: HistoryScreen },
  { id: 'technical', label: 'Technical', icon: 'M2 12h4l3-8 5 16 3-8h5', Screen: TechnicalScreen },
  { id: 'events', label: 'Events', icon: 'M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01', Screen: EventsScreen },
  { id: 'reports', label: 'Reports', icon: 'M6 2h8l5 5v15H6zM14 2v5h5M9 13h7M9 17h7', Screen: ReportsScreen },
  { id: 'settings', label: 'Settings', icon: 'M4 7h10M18 7h2M4 17h2M10 17h10M16 5v4M8 15v4', Screen: SettingsScreen },
]

const pageFromAddress = () => pages.find((page) => `#${page.id}` === window.location.hash) ?? pages[0]

export default function App() {
  const [page, setPage] = useState(pageFromAddress)
  useEffect(() => {
    const update = () => {
      setPage(pageFromAddress())
      window.scrollTo(0, 0)
    }
    window.addEventListener('hashchange', update)
    return () => window.removeEventListener('hashchange', update)
  }, [])
  useEffect(() => {
    document.title = `${page.label} · Solar dashboard`
  }, [page])

  return (
    <>
      <nav aria-label="Primary">
        {pages.map(({ id, label, icon }) => (
          <a key={id} href={`#${id}`} aria-current={id === page.id ? 'page' : undefined}>
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d={icon} />
            </svg>
            {label}
          </a>
        ))}
      </nav>
      <main>
        <page.Screen />
      </main>
    </>
  )
}
