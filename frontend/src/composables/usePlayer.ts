import { computed, nextTick, onUnmounted, ref } from 'vue'
import { desktop, type Hit, type Status } from '../api/desktop'
import type { LyricLine } from '../music/lyrics'
import { artist, tracks } from '../music/demoTracks'
import type { ShufflePosition } from '../music/shuffle'
import { localAudio } from '../music/localLibrary'
import { observePlayback, type PlaybackObserver } from '../music/playbackTrace'
import { useLocalLibrary } from './useLocalLibrary'
import { useFavorites } from './useFavorites'
import { requestMessage } from './music/requestMessage'
import { useAccount } from './music/useAccount'
import { useLyrics } from './music/useLyrics'
import { usePlaybackClock } from './music/usePlaybackClock'
import { useQueue } from './music/useQueue'
import { useSearch } from './music/useSearch'
import { useVolume } from './music/useVolume'

type Page = 'player' | 'library' | 'favorites'
export type Song = Hit & { online: boolean; lines: readonly LyricLine[] }
const demos: Song[] = tracks.map((t) => ({
  ...t,
  artist,
  album: '月面来信',
  cover: `/${t.id}.jpg`,
  online: false,
}))

export function usePlayer() {
  const { imported, libraryBusy, libraryMessage, importFiles } = useLocalLibrary()
  const library = computed(() => [...demos, ...imported.value])
  const page = ref<Page>('player')
  const { query, hits, searching, loading, searchError, more, loadMore } = useSearch()
  const error = ref('')
  const { status, accountBusy, accountNotice, canReauthorize, account, handleSessionError } =
    useAccount(error, onStatusChanged)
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
  const queue = useQueue(track, library)
  const stepDirection = ref(0)
  const time = ref(0),
    duration = ref(track.value.duration)
  const { muted, volume } = useVolume()
  const { activeLine, lyricMessage, loadLyrics } = useLyrics(track, time)
  const { playing, rate } = usePlaybackClock(
    audio,
    time,
    () => track.value.lines[activeLine.value + 1]?.[0],
  )
  const preview = ref(false),
    resolving = ref(false)
  let selection = 0
  let request: AbortController | undefined
  let trace: PlaybackObserver | undefined

  function cancelSelection() {
    ++selection
    request?.abort()
    request = undefined
    resolving.value = false
  }

  function releaseMedia() {
    trace?.stop()
    trace = undefined
    audio.value?.pause()
    if (src.value.startsWith('blob:')) URL.revokeObjectURL(src.value)
    else desktop.releaseMedia(src.value)
  }

  async function start() {
    const attempt = selection
    const current = trace
    try {
      await audio.value?.play()
    } catch (cause) {
      if (attempt !== selection || current !== trace) return
      if (cause instanceof DOMException && cause.name === 'AbortError') return
      current?.rejected()
      error.value = '音频未能播放，请重试。'
    }
  }

  async function select(s: Song, playlist?: Song[], position?: ShufflePosition, direction = 0) {
    cancelSelection()
    const attempt = selection
    resolving.value = true
    error.value = ''
    try {
      const retry = queue.isCurrent(s) && !!audio.value?.error
      if (s.online) request = new AbortController()
      const media = s.online
        ? await desktop.play(s, attempt, isLiked(s), retry, request?.signal)
        : undefined
      const file =
        media?.file ?? (!s.online && s.id.startsWith('file:') ? await localAudio(s.id) : undefined)
      if (attempt !== selection) {
        if (media) desktop.releaseMedia(media.url)
        return
      }
      request = undefined
      releaseMedia()
      stepDirection.value = direction
      queue.commit(s, playlist, position)
      void loadLyrics(media?.lyrics)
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
      if (attempt === selection && !handleSessionError(e)) error.value = requestMessage(e)
    } finally {
      if (attempt === selection) {
        request = undefined
        resolving.value = false
      }
    }
  }

  function step(direction: number) {
    const next = queue.next(direction)
    if (next) void select(next.song, next.playlist, next.position, direction)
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
      time.value = audio.value.currentTime
    }
  }

  function onStatusChanged(previous: Status, next: Status, logout: boolean) {
    if (previous.reauthorize && !next.reauthorize && next.loggedIn && !favoritesReady.value)
      void refreshFavorites()
    const leftSession =
      previous.loggedIn && (!next.loggedIn || previous.sessionVersion !== next.sessionVersion)
    if (!logout && !leftSession) {
      if (!previous.loggedIn && next.loggedIn && request) cancelSelection()
      return
    }

    cancelSelection()
    queue.removeOnline()
    if (!track.value.online) return
    releaseMedia()
    stepDirection.value = 0
    track.value = demos[0]!
    void loadLyrics()
    src.value = '/earthrise.mp3'
    time.value = 0
    duration.value = demos[0]!.duration
    preview.value = false
  }

  onUnmounted(() => {
    cancelSelection()
    releaseMedia()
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
    rate,
    muted,
    volume,
    preview,
    resolving,
    error,
    select,
    step,
    stepDirection,
    shuffle: queue.shuffle,
    toggleMode: queue.toggleMode,
    toggle,
    seek,
    activeLine,
    lyricMessage,
    libraryBusy,
    libraryMessage,
    importFiles,
    status,
    accountBusy,
    accountNotice,
    canReauthorize,
    account,
  }
}
