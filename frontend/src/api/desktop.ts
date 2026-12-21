import type { UnlockRegion } from '../music/desktopLyrics'
import { milliseconds } from '../music/playbackTrace'

export type Hit = {
  id: string
  name: string
  artist: string
  album: string
  cover: string
  duration: number
}
export type Status = {
  configured: boolean
  loggedIn: boolean
  sessionVersion: number
  reauthorize: boolean
  pending: boolean
  restore: '' | 'checking' | 'retry'
  message: string
}

export class SessionExpiredError extends Error {
  readonly status: Status

  constructor(message: string, status: Status) {
    super(message)
    this.status = status
  }
}

export type Lyrics = { text?: string; urls?: string[] }
type Playback = { url: string; preview: boolean; lyrics: Lyrics; file?: Blob }
type SongPage = { songs: Hit[]; more: boolean; next: number }

// WebView2 serves the MyGo protocol on this host even when Vite serves the page.
const apiBase = import.meta.env.DEV && 'mygo' in window ? 'http://mygo.localhost/api/' : '/api/'

async function response(route: string, method = 'GET') {
  const res = await fetch(apiBase + route, {
    method,
    headers: { 'X-HW-Music': 'desktop' },
    cache: 'no-store',
  })
  if (!res.ok && res.headers.get('content-type')?.includes('application/json')) {
    const { error, status } = await res.json()
    if (res.status === 401 && status) throw new SessionExpiredError(error, status)
    throw new Error(error || '请求失败，请重试。')
  }
  return res
}
async function request<T>(route: string, method = 'GET'): Promise<T> {
  const res = await response(route, method)
  if (!res.headers.get('content-type')?.includes('application/json'))
    throw new Error('在线功能请在 HW Music 桌面客户端中使用。')
  return res.json()
}

function onDesktopEvent<T>(event: string, listener: (value: T) => void) {
  const bridge = (
    window as Window & {
      mygo?: { on(event: string, listener: (value: T) => void): () => void }
    }
  ).mygo
  return bridge?.on(event, listener)
}

export const desktop = {
  lyricsWindow(
    action: 'open' | 'lock' | 'unlock' | 'close',
    channel: string,
    region?: UnlockRegion,
  ) {
    const params = new URLSearchParams({ action, channel })
    if (region) params.set('region', JSON.stringify(region))
    return request('desktop-lyrics?' + params, 'POST')
  },
  onLyricsClosed: (listener: (channel: string) => void) =>
    onDesktopEvent('desktop-lyrics-closed', listener),
  onLyricsHover: (listener: (inside: boolean) => void) =>
    onDesktopEvent('desktop-lyrics-hover', listener),
  onSessionExpired: (listener: (version: number) => void) =>
    onDesktopEvent('session-expired', listener),
  onReauthorize: (listener: (version: number) => void) =>
    onDesktopEvent('session-reauthorize', listener),
  status: () => request<Status>('status'),
  login: (reauthorize: boolean) =>
    request<Status>(reauthorize ? 'login?reauthorize=1' : 'login', 'POST'),
  logout: () => request<Status>('logout', 'POST'),
  search: (q: string, start: number) =>
    request<SongPage>('search?' + new URLSearchParams({ q, start: String(start) })),
  favorites: (start: number, sessionVersion: number) =>
    request<SongPage>(`favorites?start=${start}&sessionVersion=${sessionVersion}`),
  setFavorite(id: string, liked: boolean, sessionVersion: number) {
    const params = new URLSearchParams({
      id,
      liked: liked ? '1' : '0',
      sessionVersion: String(sessionVersion),
    })
    return request('favorites?' + params, 'POST')
  },
  lyricText: async (url: string) => {
    const res = await response('lyrics?' + new URLSearchParams({ url }))
    if (!res.ok || !res.headers.get('content-type')?.includes('application/octet-stream'))
      throw new Error('歌词下载失败。')
    const bytes = new Uint8Array(await res.arrayBuffer())
    if (bytes[0] === 255 && bytes[1] === 254) return new TextDecoder('utf-16le').decode(bytes)
    if (bytes[0] === 254 && bytes[1] === 255) return new TextDecoder('utf-16be').decode(bytes)
    try {
      return new TextDecoder('utf-8', { fatal: true }).decode(bytes)
    } catch {
      return new TextDecoder('gbk').decode(bytes)
    }
  },
  reportPlayback(params: URLSearchParams) {
    void response('playback-event?' + params, 'POST').catch(() => {
      // Diagnostics must not interrupt playback.
    })
  },
  async play(song: Hit, attempt: number, favorite: boolean, refresh: boolean): Promise<Playback> {
    const params = new URLSearchParams({
      id: song.id,
      attempt: String(attempt),
      durationMs: String(milliseconds(song.duration)),
    })
    if (favorite) params.set('favorite', '1')
    const route = 'play?' + params
    if (!refresh) {
      const res = await response(route)
      const type = res.headers.get('content-type') ?? ''
      if (type.includes('application/json')) return res.json()
      if (!type.includes('multipart/form-data'))
        throw new Error('在线功能请在 HW Music 桌面客户端中使用。')
      try {
        const data = await res.formData()
        const file = data.get('audio')
        const meta = data.get('metadata')
        if (file instanceof Blob && file.size && typeof meta === 'string') {
          const { preview, lyrics } = JSON.parse(meta)
          if (typeof preview === 'boolean' && lyrics) return { file, preview, lyrics, url: '' }
        }
      } catch {
        // 损坏或不完整的缓存按未命中处理。
      }
    }
    return request<Playback>(route + '&refresh=1')
  },
}
