import type { LyricLine } from './lyrics'

export type UnlockRegion = { left: number; top: number; right: number; bottom: number }
export type LyricsCommand =
  | 'ready'
  | 'previous'
  | 'toggle'
  | 'next'
  | 'unlock'
  | 'close'
  | { lock: UnlockRegion }
export type LyricsUpdate = {
  pair: ReturnType<typeof lyricPair>
  time: number
  duration: number
  rate: number
  playing: boolean
  resolving: boolean
  locked: boolean
}
export type LyricsClock = LyricsUpdate & { sampledAt: number }

export function mediaTimeAt(clock: LyricsClock, now: number) {
  const elapsed = Math.max(0, now - clock.sampledAt) / 1000
  return Math.max(0, Math.min(clock.duration || Infinity, clock.time + elapsed * clock.rate))
}

export function lyricPair(
  lines: readonly LyricLine[],
  active: number,
  duration: number,
  title: string,
  message: string,
) {
  const original = (index: number) => lines[index]?.[1].split('\n')[0] ?? ''
  const untimed = { start: 0, end: 0 }
  if (!lines.length) return { current: title, next: message || '暂无歌词', ...untimed }
  if (active < 0) {
    if (lines[0]![0] === null) return { current: original(0), next: original(1), ...untimed }
    return { current: title, next: original(0), ...untimed }
  }
  const start = lines[active]![0]!
  const end = lines[active + 1]?.[0] ?? duration
  return { current: original(active), next: original(active + 1), start, end }
}

export function lyricProgress(clock: LyricsClock, now: number) {
  const { start, end } = clock.pair
  if (end <= start) return 100
  return Math.min(100, Math.max(0, ((mediaTimeAt(clock, now) - start) / (end - start)) * 100))
}
