export type LyricLine = readonly [number | null, string]

// Timed lyrics are sorted at parse time. Plain lyrics have no active line.
export function activeLineAt(lines: readonly LyricLine[], time: number) {
  let lo = 0
  let hi = lines.length
  while (lo < hi) {
    const mid = Math.floor((lo + hi) / 2)
    const start = lines[mid]![0]
    if (start !== null && start <= time) lo = mid + 1
    else hi = mid
  }
  return lo - 1
}

function lyricText(value: string) {
  return value
    .split('^')
    .map((part) => part.trim())
    .filter(Boolean)
    .join('\n')
}

export function parseLyrics(raw: string): LyricLine[] {
  const timed: [number, string][] = []
  const plain: LyricLine[] = []
  const offset = Number(raw.match(/^\s*\[offset:\s*([+-]?\d+)\s*\]/im)?.[1] ?? 0) / 1000
  for (const row of raw.trim().split(/\r?\n/)) {
    const line = row.trim()
    if (!line || /^\[[a-z]+:/i.test(line)) continue
    const wordLine = /^\[(\d+),\d+\](.*)$/.exec(line)
    if (wordLine) {
      const text = lyricText(wordLine[2]!.replace(/<\d+,\d+>/g, ''))
      if (text) timed.push([Number(wordLine[1]) / 1000, text])
      continue
    }
    const prefix = /^(?:\[\d+:\d{1,2}(?:[.:]\d{1,3})?\])+/.exec(line)
    if (!prefix) {
      const text = lyricText(line)
      if (text && !/^[<[{]/.test(line)) plain.push([null, text])
      continue
    }
    const text = lyricText(line.slice(prefix[0].length))
    if (!text) continue
    for (const match of prefix[0].matchAll(/\[(\d+):(\d{1,2})(?:[.:](\d{1,3}))?\]/g)) {
      const seconds = Number(match[1]) * 60 + Number(match[2]) + Number('0.' + (match[3] ?? 0))
      timed.push([Math.max(0, seconds - offset), text])
    }
  }
  return timed.length ? timed.sort((a, b) => a[0] - b[0]) : plain
}
