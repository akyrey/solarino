import { useCallback, useState } from 'react'

const initialWidth = 640

/** Measures an element, so charts can draw text at its real size on every screen.
 * It works through a callback, because a chart may only appear once there is data. */
export function useWidth<T extends HTMLElement>() {
  const [width, setWidth] = useState(initialWidth)
  const ref = useCallback((element: T | null) => {
    if (!element || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(([entry]) => setWidth(Math.max(entry.contentRect.width, 200)))
    observer.observe(element)
    return () => observer.disconnect()
  }, [])
  return [ref, width] as const
}
