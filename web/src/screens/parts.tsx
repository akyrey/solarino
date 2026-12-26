import type { ReactNode } from 'react'
import type { Loaded } from '../lib/api.ts'

export function Tile({ label, value, note }: { label: string; value: string; note?: string }) {
  return (
    <div className="tile">
      <dt>{label}</dt>
      <dd>
        {value}
        {note && <small>{note}</small>}
      </dd>
    </div>
  )
}

/** Shows loaded data, keeping older data visible while newer data loads or fails to. */
export function Loader<T>({ state, children }: { state: Loaded<T>; children: (data: T) => ReactNode }) {
  return (
    <>
      {state.error && (
        <p className="problem" role="alert">
          {state.error}{' '}
          <button type="button" onClick={() => window.location.reload()}>
            Reload
          </button>
        </p>
      )}
      {state.data === null && !state.error && <p className="empty">Loading…</p>}
      {state.data !== null && <div className="stack">{children(state.data)}</div>}
    </>
  )
}
