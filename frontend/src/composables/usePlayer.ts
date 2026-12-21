import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { desktop, SessionExpiredError, type Hit, type Lyrics, type Status } from '../api/desktop'
import { activeLineAt, parseLyrics, type LyricLine } from '../music/lyrics'
import { artist, tracks } from '../music/demoTracks'
import { shuffleStep } from '../music/shuffle'
import { localAudio } from '../music/localLibrary'
import { observePlayback, type PlaybackObserver } from '../music/playbackTrace'
import { useLocalLibrary } from './useLocalLibrary'
import { useFavorites } from './useFavorites'

type Page = 'player' | 'library' | 'favorites'
export type Song = Hit & { online: boolean; lines: readonly LyricLine[] }
const demos: Song[] = tracks.map((t) => ({
  ...t,
  artist,
  album: '月面来信',
  cover: `/${t.id}.jpg`,
  online: false,
}))
function message(cause: unknown) {
  return cause instanceof Error ? cause.message : '请求失败，请重试。'
}
const volumeKey = 'hw-music.volume'
function readVolume(): { level: number; muted: boolean } {
  try {
    const saved = JSON.parse(localStorage.getItem(volumeKey) || 'null')
    if (
      Number.isInteger(saved?.level) &&
      saved.level > 0 &&
      saved.level <= 100 &&
      typeof saved.muted === 'boolean'
    )
      return { level: saved.level, muted: saved.muted }
  } catch {
    // 无法读取设置时使用默认音量。
  }
  return { level: 100, muted: false }
}
export function usePlayer() {
  const { imported, libraryBusy, libraryMessage, importFiles } = useLocalLibrary()
  const library = computed(() => [...demos, ...imported.value])
  const page = ref<Page>('player'),
    query = ref(''),
    hits = ref<Song[]>([]),
    searching = computed(() => !!query.value.trim())
  const loading = ref(false),
    more = ref(false),
    searchError = ref(''),
    nextOffset = ref(0)
  let generation = 0,
    timer: number | undefined
  async function fetchPage(q: string, offset: number, version: number) {
    loading.value = true
    searchError.value = ''
    try {
      const data = await desktop.search(q, offset)
      if (version !== generation) return
      const ids = new Set(hits.value.map((s) => s.id))
      for (const row of data.songs)
        if (!ids.has(row.id)) {
          hits.value.push({ ...row, online: true, lines: [] })
          ids.add(row.id)
        }
      nextOffset.value = data.next
      more.value = data.more
    } catch (e) {
      if (version === generation) searchError.value = message(e)
    } finally {
      if (version === generation) loading.value = false
    }
  }
  watch(query, (value) => {
    const version = ++generation
    clearTimeout(timer)
    hits.value = []
    more.value = false
    nextOffset.value = 0
    searchError.value = ''
    loading.value = !!value.trim()
    if (value.trim()) timer = window.setTimeout(() => void fetchPage(value.trim(), 0, version), 350)
  })
  function loadMore() {
    if (!loading.value && searching.value)
      void fetchPage(query.value.trim(), nextOffset.value, generation)
  }
  const key = (s: Song) => (s.online ? 'hw:' + s.id : s.id)
  const error = ref('')
  const status = ref<Status>({
    configured: false,
    loggedIn: false,
    sessionVersion: 0,
    reauthorize: false,
    pending: false,
    restore: '',
    message: '',
  })
  const {
    online,
    isLiked,
    favorite,
    favoriteDisabled,
    refreshFavorites,
    loading: favoritesLoading,
    busy: favoritesBusy,
    ready: favoritesReady,
  } = useFavorites(desktop, status, error, handleSessionError)
  const visibleTracks = computed<Song[]>(() => {
    if (searching.value) return hits.value
    if (page.value === 'favorites')
      return [
        ...library.value.filter(isLiked),
        ...online.value.map((x) => ({ ...x, online: true, lines: [] })),
      ]
    return library.value
  })
  const showPlayer = computed(() => page.value === 'player' && !searching.value)
  function navigate(to: Page) {
    query.value = ''
    page.value = to
    if (to === 'favorites') void refreshFavorites()
  }

  const track = ref<Song>(demos[0]!),
    src = ref('/earthrise.mp3'),
    audio = ref<HTMLAudioElement>()
  const queue = ref<Song[]>([...demos])
  let shufflePosition: ReturnType<typeof shuffleStep> | undefined
  const shuffle = ref(false)
  try {
    shuffle.value = localStorage.getItem('hw-music.play-mode') === 'shuffle'
  } catch {
    // 默认列表循环。
  }
  function toggleMode() {
    shuffle.value = !shuffle.value
    shufflePosition = undefined
    try {
      localStorage.setItem('hw-music.play-mode', shuffle.value ? 'shuffle' : 'loop')
    } catch {
      // 存储不可写时，播放模式仍在本次会话中生效。
    }
  }
  const time = ref(0),
    duration = ref(track.value.duration),
    playing = ref(false)
  const savedVolume = readVolume()
  const level = ref(savedVolume.level)
  const muted = ref(savedVolume.muted)
  const volume = computed({
    get: () => (muted.value ? 0 : level.value),
    set(percent: number) {
      muted.value = percent === 0
      if (percent > 0) level.value = percent
    },
  })
  watch([level, muted], ([level, muted]) => {
    try {
      localStorage.setItem(volumeKey, JSON.stringify({ level, muted }))
    } catch {
      // 存储不可写时，音量设置仍在本次会话中生效。
    }
  })
  const preview = ref(false),
    resolving = ref(false)
  let selection = 0
  const lyricMessage = ref('')
  let lyricVersion = 0
  async function loadLyrics(sources: Lyrics, version: number) {
    let failed = false
    let lines = parseLyrics(sources.text ?? '')
    for (const url of sources.urls ?? []) {
      if (lines.some(([second]) => second !== null)) break
      try {
        const parsed = parseLyrics(await desktop.lyricText(url))
        if (parsed.length) lines = parsed
      } catch {
        failed = true
      }
      if (version !== lyricVersion) return
    }
    if (version !== lyricVersion) return
    track.value = { ...track.value, lines }
    lyricMessage.value = lines.length ? '' : failed ? '歌词加载失败。' : '暂无歌词'
  }
  let trace: PlaybackObserver | undefined
  async function start() {
    const current = trace
    try {
      await audio.value?.play()
    } catch (cause) {
      if (!(cause instanceof DOMException && cause.name === 'AbortError')) {
        if (current === trace) current?.rejected()
        error.value = '音频未能播放，请重试。'
      }
    }
  }
  async function select(s: Song, playlist?: Song[], position?: ReturnType<typeof shuffleStep>) {
    const attempt = ++selection
    resolving.value = true
    error.value = ''
    try {
      const retry = key(s) === key(track.value) && !!audio.value?.error
      const media = s.online ? await desktop.play(s, attempt, isLiked(s), retry) : undefined
      const file =
        media?.file ?? (!s.online && s.id.startsWith('file:') ? await localAudio(s.id) : undefined)
      if (attempt !== selection) return
      trace?.stop()
      trace = undefined
      audio.value?.pause()
      if (playlist) queue.value = [...playlist]
      else if (s.online !== track.value.online) queue.value = s.online ? [] : [...library.value]
      if (!queue.value.some((t) => key(t) === key(s))) queue.value.push(s)
      shufflePosition = shuffle.value ? position : undefined
      const version = ++lyricVersion
      track.value = s
      lyricMessage.value = media ? '正在加载歌词…' : file ? '暂无歌词' : ''
      if (media) void loadLyrics(media.lyrics, version)
      if (src.value.startsWith('blob:')) URL.revokeObjectURL(src.value)
      src.value = file ? URL.createObjectURL(file) : (media?.url ?? '/' + s.id + '.mp3')
      preview.value = media?.preview ?? false
      time.value = 0
      duration.value = s.duration
      await nextTick()
      if (attempt !== selection) return
      if (media && audio.value)
        trace = observePlayback(
          audio.value,
          { id: s.id, attempt, cached: !!file, preview: media.preview },
          desktop.reportPlayback,
        )
      audio.value?.load()
      await start()
    } catch (e) {
      if (!handleSessionError(e) && attempt === selection) error.value = message(e)
    } finally {
      if (attempt === selection) resolving.value = false
    }
  }
  function step(direction: number) {
    const pos = queue.value.findIndex((t) => key(t) === key(track.value))
    const length = queue.value.length
    if (pos < 0 || !length) return
    const position = shuffle.value
      ? shuffleStep(length, pos, direction, shufflePosition)
      : undefined
    const index = position ? position.order[position.cursor]! : (pos + direction + length) % length
    void select(queue.value[index]!, queue.value, position)
  }
  function toggle() {
    error.value = ''
    if (audio.value?.error) {
      void select(track.value)
      return
    }
    if (audio.value?.paused) void start()
    else audio.value?.pause()
  }
  function seek(seconds: number) {
    if (audio.value && Number.isFinite(audio.value.duration)) {
      audio.value.currentTime = seconds
      time.value = seconds
    }
  }
  const activeLine = computed(() => activeLineAt(track.value.lines, time.value))
  let disposed = false
  let accountChange = 0
  let poll: number | undefined
  const accountBusy = ref(false)

  function applyStatus(next: Status, logout = false) {
    const previous = status.value
    status.value = next
    if (previous.reauthorize && !next.reauthorize && next.loggedIn && !favoritesReady.value)
      void refreshFavorites()
    const leftSession =
      previous.loggedIn && (!next.loggedIn || previous.sessionVersion !== next.sessionVersion)
    if (!logout && !leftSession) return

    ++selection
    resolving.value = false
    shufflePosition = undefined
    if (!track.value.online) {
      queue.value = queue.value.filter((song) => !song.online)
      return
    }
    ++lyricVersion
    lyricMessage.value = ''
    trace?.stop()
    trace = undefined
    queue.value = [...library.value]
    audio.value?.pause()
    track.value = demos[0]!
    if (src.value.startsWith('blob:')) URL.revokeObjectURL(src.value)
    src.value = '/earthrise.mp3'
    time.value = 0
    duration.value = demos[0]!.duration
    preview.value = false
  }

  function handleSessionError(cause: unknown) {
    if (!(cause instanceof SessionExpiredError)) return false
    const next = cause.status
    if (
      !disposed &&
      status.value.loggedIn &&
      !next.loggedIn &&
      next.sessionVersion === status.value.sessionVersion
    ) {
      applyStatus(next)
    }
    return true
  }

  async function refresh() {
    const version = accountChange
    const previous = status.value
    try {
      const next = await desktop.status()
      if (disposed || accountChange !== version || previous !== status.value) return
      applyStatus(next)
    } catch (e) {
      if (disposed || accountChange !== version || previous !== status.value) return
      error.value = message(e)
    }
    clearTimeout(poll)
    if (!disposed && status.value.pending) poll = window.setTimeout(refresh, 950)
  }
  async function account(logout = status.value.loggedIn, reauthorize = false) {
    if (accountBusy.value || status.value.pending) return
    accountBusy.value = true
    ++accountChange
    clearTimeout(poll)
    error.value = ''
    try {
      const next = logout ? await desktop.logout() : await desktop.login(reauthorize)
      if (!disposed) applyStatus(next, logout)
    } catch (e) {
      if (!disposed) error.value = message(e)
    } finally {
      if (!disposed) await refresh()
      accountBusy.value = false
    }
  }
  function syncSession(version: number) {
    if (!disposed && status.value.loggedIn && version === status.value.sessionVersion)
      void refresh()
  }
  const offSessionExpired = desktop.onSessionExpired(syncSession)
  const offReauthorize = desktop.onReauthorize(syncSession)
  onMounted(refresh)
  onUnmounted(() => {
    disposed = true
    offSessionExpired?.()
    offReauthorize?.()
    trace?.stop()
    if (src.value.startsWith('blob:')) URL.revokeObjectURL(src.value)
    ++lyricVersion
    clearTimeout(timer)
    clearTimeout(poll)
    ++generation
    ++selection
  })
  return {
    page,
    query,
    visibleTracks,
    searching,
    loading,
    searchError,
    more,
    loadMore,
    showPlayer,
    navigate,
    favorite,
    isLiked,
    favoriteDisabled,
    refreshFavorites,
    favoritesLoading,
    favoritesBusy,
    favoritesReady,
    track,
    src,
    audio,
    time,
    duration,
    playing,
    muted,
    volume,
    preview,
    resolving,
    error,
    select,
    step,
    shuffle,
    toggleMode,
    toggle,
    seek,
    activeLine,
    lyricMessage,
    libraryBusy,
    libraryMessage,
    importFiles,
    status,
    accountBusy,
    account,
  }
}
