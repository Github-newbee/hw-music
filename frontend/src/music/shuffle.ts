// Indices refer to the original playlist so switching modes preserves its order.
export type ShufflePosition = { order: number[]; cursor: number }

function randomOrder(length: number) {
  const order = Array.from({ length }, (_, i) => i)
  for (let i = length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1))
    ;[order[i], order[j]] = [order[j]!, order[i]!]
  }
  return order
}

export function shuffleStep(
  length: number,
  current: number,
  direction: number,
  position?: ShufflePosition,
): ShufflePosition {
  let order = position?.order
  if (!order) order = [current, ...randomOrder(length).filter((i) => i !== current)]
  let cursor = (position?.cursor ?? 0) + direction
  if (cursor < 0 || cursor >= order.length) {
    const cycle = randomOrder(length)
    const edge = cursor < 0 ? length - 1 : 0
    if (length > 1 && cycle[edge] === current) {
      const other = (edge + 1 + Math.floor(Math.random() * (length - 1))) % length
      ;[cycle[edge], cycle[other]] = [cycle[other]!, cycle[edge]!]
    }
    // Keep the adjacent round so reversing direction retraces the same songs.
    if (cursor < 0) {
      order = [...cycle, ...order.slice(0, length)]
      cursor = length - 1
    } else {
      order = [...order.slice(-length), ...cycle]
      cursor = length
    }
  }
  return { order, cursor }
}
