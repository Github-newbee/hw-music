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
export type LyricsSheet = {
  lines: readonly LyricLine[]
  title: string
  message: string
}
export type LyricsClock = {
  time: number
  duration: number
  sampledAt: number
  rate: number
  playing: boolean
  resolving: boolean
  locked: boolean
}
export type LyricsUpdate = ({ type: 'lyrics' } & LyricsSheet) | ({ type: 'clock' } & LyricsClock)

export function mediaTimeAt(clock: LyricsClock, now: number) {
  const elapsed = Math.max(0, now - clock.sampledAt) / 1000
  return Math.max(0, Math.min(clock.duration || Infinity, clock.time + elapsed * clock.rate))
}

export function lyricPair(
  lines: readonly LyricLine[],
  active: number,
  time: number,
  duration: number,
  title: string,
  message: string,
) {
  const original = (index: number) => lines[index]?.[1].split('\n')[0] ?? ''
  if (!lines.length) return { current: title, next: message || '暂无歌词', progress: 100 }
  if (active < 0) {
    if (lines[0]![0] === null) return { current: original(0), next: original(1), progress: 100 }
    return { current: title, next: original(0), progress: 100 }
  }
  const start = lines[active]![0]!
  const end = lines[active + 1]?.[0] ?? duration
  const progress =
    end > start ? Math.min(100, Math.max(0, ((time - start) / (end - start)) * 100)) : 100
  return { current: original(active), next: original(active + 1), progress }
}
