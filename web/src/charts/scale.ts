/** Round axis values that cover the range from low to high in about four steps. */
export function niceTicks(low: number, high: number, steps = 4): number[] {
  const span = high - low || Math.abs(high) || 1
  const rough = span / steps
  const magnitude = 10 ** Math.floor(Math.log10(rough))
  const step = [1, 2, 2.5, 5, 10].map((factor) => factor * magnitude).find((size) => size >= rough * 0.999) ?? rough
  const first = Math.floor(low / step + 1e-9)
  const last = Math.ceil(high / step - 1e-9)
  return Array.from({ length: Math.max(last - first, 1) + 1 }, (_, index) => Number(((first + index) * step).toPrecision(12)))
}

export const position = (value: number, low: number, high: number, length: number) =>
  ((value - low) / (high - low || 1)) * length

/** The index of the sorted value closest to the target. */
export function nearestIndex(values: readonly number[], target: number): number {
  return values.reduce((best, value, index) => (Math.abs(value - target) < Math.abs(values[best] - target) ? index : best), 0)
}

/** An SVG path through the points, broken wherever a value is missing. */
export function linePath(points: readonly ({ x: number; y: number } | null)[]): string {
  return points
    .map((point, index) => {
      if (!point) return ''
      return `${index === 0 || !points[index - 1] ? 'M' : 'L'}${point.x.toFixed(1)},${point.y.toFixed(1)}`
    })
    .join('')
}
