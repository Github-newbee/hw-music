import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { desktop, type Hit, type Lyrics, type Status } from '../api/desktop'
import { activeLineAt, parseLyrics, type LyricLine } from '../music/lyrics'
import { artist, tracks } from '../music/demoTracks'
import { shuffleStep } from '../music/shuffle'
import { localAudio } from '../music/localLibrary'
import { useLocalLibrary } from './useLocalLibrary'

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
function stored<T>(key: string, fallback: T[]): T[] {
  try {
    const value = JSON.parse(localStorage.getItem(key) || 'null')
    return Array.isArray(value) ? value : fallback
  } catch {
    return fallback
  }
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
  const liked = ref<string[]>(stored('hw-music.favorites', []))
  const saved = ref<Hit[]>(stored('hw-music.saved-online', []))
  const key = (s: Song) => (s.online ? 'hw:' + s.id : s.id)
  const likedIds = computed(() => new Set(liked.value))
  const isLiked = (s: Song) => likedIds.value.has(key(s))
  let removedDuringImport: Set<string> | undefined
  function favorite(s: Song) {
    const id = key(s)
    liked.value = isLiked(s) ? liked.value.filter((i) => i !== id) : [...liked.value, id]
    if (s.online) {
      if (!isLiked(s)) removedDuringImport?.add(s.id)
      saved.value = saved.value.filter((row) => row.id !== s.id)
      if (isLiked(s))
        saved.value.push({
          id: s.id,
          name: s.name,
          artist: s.artist,
          album: s.album,
          cover: s.cover,
          duration: s.duration,
        })
    }
    persistFavorites()
  }
  function persistFavorites() {
    try {
      localStorage.setItem('hw-music.saved-online', JSON.stringify(saved.value))
      localStorage.setItem('hw-music.favorites', JSON.stringify(liked.value))
    } catch {
      error.value = '本机收藏未能保存，本次更改仅在当前会话中有效。'
    }
  }
  const visibleTracks = computed<Song[]>(() => {
    if (searching.value) return hits.value
    if (page.value === 'favorites')
      return [
        ...library.value,
        ...saved.value.map((x) => ({ ...x, online: true, lines: [] })),
      ].filter(isLiked)
    return library.value
  })
  const showPlayer = computed(() => page.value === 'player' && !searching.value)
  function navigate(to: Page) {
    query.value = ''
    page.value = to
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
  const error = ref(''),
    preview = ref(false),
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
  async function start() {
    try {
      await audio.value?.play()
    } catch (cause) {
      if (!(cause instanceof DOMException && cause.name === 'AbortError'))
        error.value = '音频未能播放，请重试。'
    }
  }
  async function select(s: Song, playlist?: Song[], position?: ReturnType<typeof shuffleStep>) {
    const attempt = ++selection
    resolving.value = true
    error.value = ''
    try {
      const retry = key(s) === key(track.value) && !!audio.value?.error
      const media = s.online ? await desktop.play(s.id, retry) : undefined
      const file =
        media?.file ?? (!s.online && s.id.startsWith('file:') ? await localAudio(s.id) : undefined)
      if (attempt !== selection) return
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
      audio.value?.load()
      await start()
    } catch (e) {
      if (attempt === selection) error.value = message(e)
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
  const status = ref<Status>({
    configured: false,
    loggedIn: false,
    pending: false,
    restore: '',
    message: '',
  })
  watch(
    () => status.value.loggedIn,
    async (loggedIn, _, onCleanup) => {
      if (!loggedIn) return
      const removed = new Set<string>()
      removedDuringImport = removed
      onCleanup(() => {
        removedDuringImport = undefined
      })
      const imported = new Map<string, Hit>()
      try {
        let offset = 0
        while (true) {
          const page = await desktop.favorites(offset)
          if (removedDuringImport !== removed) return
          for (const song of page.songs) imported.set(song.id, song)
          if (!page.more) break
          if (page.next <= offset) throw new Error('收藏分页位置无效。')
          offset = page.next
        }
        const rows = new Map(saved.value.map((song) => [song.id, song]))
        const ids = new Set(liked.value)
        for (const [id, song] of imported) {
          if (removed.has(id)) continue
          rows.set(id, song)
          ids.add('hw:' + id)
        }
        saved.value = [...rows.values()]
        liked.value = [...ids]
        persistFavorites()
      } catch (e) {
        if (removedDuringImport === removed) error.value = '未能导入帐号收藏：' + message(e)
      } finally {
        if (removedDuringImport === removed) removedDuringImport = undefined
      }
    },
    { flush: 'sync' },
  )
  let disposed = false
  let poll: number | undefined
  async function refresh() {
    try {
      const next = await desktop.status()
      if (disposed) return
      status.value = next
    } catch (e) {
      error.value = message(e)
    }
    clearTimeout(poll)
    if (!disposed && status.value.pending) poll = window.setTimeout(refresh, 950)
  }
  async function account(logout = status.value.loggedIn) {
    error.value = ''
    try {
      status.value = logout ? await desktop.logout() : await desktop.login()
      if (logout) {
        ++lyricVersion
        lyricMessage.value = ''
        ++selection
        resolving.value = false
        if (track.value.online) {
          queue.value = [...library.value]
          shufflePosition = undefined
          audio.value?.pause()
          track.value = demos[0]!
          if (src.value.startsWith('blob:')) URL.revokeObjectURL(src.value)
          src.value = '/earthrise.mp3'
          time.value = 0
          duration.value = demos[0]!.duration
          preview.value = false
        }
      }
      await refresh()
    } catch (e) {
      error.value = message(e)
    }
  }
  onMounted(refresh)
  onUnmounted(() => {
    disposed = true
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
    account,
  }
}
