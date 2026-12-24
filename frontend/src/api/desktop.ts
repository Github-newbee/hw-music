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
const origin = import.meta.env.DEV && 'mygo' in window ? 'http://mygo.localhost' : ''
const apiBase = origin + '/api/'
const mediaBase = origin + '/media/'

async function response(route: string, method = 'GET', signal?: AbortSignal) {
  // WebView2 may not release a pending custom-protocol request until the
  // first response bytes arrive. Cancel the matching Go request as well.
  signal?.throwIfAborted()
  const headers: Record<string, string> = { 'X-HW-Music': 'desktop' }
  const id = signal && crypto.randomUUID()
  if (id) headers['X-HW-Request'] = id
  const cancel = () => {
    void response('cancel?id=' + id, 'POST').catch(() => {
      // The window may already be closed.
    })
  }
  signal?.addEventListener('abort', cancel, { once: true })
  let res: Response
  try {
    res = await fetch(apiBase + route, { method, signal, headers, cache: 'no-store' })
  } finally {
    signal?.removeEventListener('abort', cancel)
  }
  if (!res.ok && res.headers.get('content-type')?.includes('application/json')) {
    const { error, status } = await res.json()
    if (res.status === 401 && status) throw new SessionExpiredError(error, status)
    throw new Error(error || '请求失败，请重试。')
  }
  return res
}
async function request<T>(route: string, method = 'GET', signal?: AbortSignal): Promise<T> {
  const res = await response(route, method, signal)
  if (!res.headers.get('content-type')?.includes('application/json'))
    throw new Error('在线功能请在 HW Music 桌面客户端中使用。')
  return res.json()
}

function playback(media: Playback): Playback {
  if (media.url.startsWith('/media/')) media.url = origin + media.url
  return media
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
  search: (q: string, start: number, signal?: AbortSignal) =>
    request<SongPage>('search?' + new URLSearchParams({ q, start: String(start) }), 'GET', signal),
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
  releaseMedia(url: string) {
    if (!url.startsWith(mediaBase)) return
    const params = new URLSearchParams({ ticket: url.slice(mediaBase.length) })
    void response('media-release?' + params, 'POST').catch(() => {
      // Window teardown also cancels outstanding streams.
    })
  },
  async play(
    song: Hit,
    attempt: number,
    favorite: boolean,
    refresh: boolean,
    signal?: AbortSignal,
  ): Promise<Playback> {
    const params = new URLSearchParams({
      id: song.id,
      attempt: String(attempt),
      durationMs: String(milliseconds(song.duration)),
    })
    if (favorite) params.set('favorite', '1')
    const route = 'play?' + params
    if (!refresh) {
      const res = await response(route, 'GET', signal)
      const type = res.headers.get('content-type') ?? ''
      if (type.includes('application/json')) return playback(await res.json())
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
    signal?.throwIfAborted()
    return playback(await request<Playback>(route + '&refresh=1', 'GET', signal))
  },
}
