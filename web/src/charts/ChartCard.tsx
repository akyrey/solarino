import type { ReactNode } from 'react'

export type Column = { label: string; isNumber?: boolean }

type Props = {
  title: string
  note?: string
  legend?: { name: string; color: string }[]
  columns: Column[]
  rows: string[][]
  children: ReactNode
}

/** A titled chart with its legend and the same data as a table. */
export function ChartCard({ title, note, legend, columns, rows, children }: Props) {
  return (
    <section className="card">
      <h2>{title}</h2>
      {note && <p className="note">{note}</p>}
      {legend && legend.length > 1 && (
        <ul className="legend">
          {legend.map((item) => (
            <li key={item.name}>
              <span className="line-key" style={{ background: item.color }} />
              {item.name}
            </li>
          ))}
        </ul>
      )}
      {children}
      <details>
        <summary>Show as table</summary>
        <DataTable label={title} columns={columns} rows={rows} />
      </details>
    </section>
  )
}

export function DataTable({ label, columns, rows }: { label: string; columns: Column[]; rows: ReactNode[][] }) {
  const align = (index: number) => (columns[index].isNumber ? 'number' : undefined)
  return (
    <div className="table-wrapper" role="region" aria-label={label} tabIndex={0}>
      <table>
        <thead>
          <tr>
            {columns.map((column, index) => (
              <th key={column.label} scope="col" className={align(index)}>
                {column.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, position) => (
            <tr key={position}>
              {row.map((cell, index) =>
                index === 0 ? (
                  <th key={index} scope="row">
                    {cell}
                  </th>
                ) : (
                  <td key={index} className={align(index)}>
                    {cell}
                  </td>
                ),
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
