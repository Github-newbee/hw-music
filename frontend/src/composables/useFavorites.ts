import { computed, reactive, ref, watch, type Ref } from 'vue'
import type { desktop, Hit, Status } from '../api/desktop'
import type { Song } from './usePlayer'

type FavoritesApi = Pick<typeof desktop, 'favorites' | 'setFavorite'>

function stored(key: string): unknown[] {
  try {
    const value = JSON.parse(localStorage.getItem(key) || 'null')
    return Array.isArray(value) ? value : []
  } catch {
    return []
  }
}

function savedSongs() {
  const songs = new Map<string, Hit>()
  for (const value of stored('hw-music.saved-online')) {
    if (!value || typeof value !== 'object') continue
    const { id, name, artist, album, cover, duration } = value as Partial<Hit>
    if (typeof id !== 'string' || !id.trim() || typeof name !== 'string' || !name.trim()) continue
    songs.set(id, {
      id,
      name,
      artist: typeof artist === 'string' ? artist : '',
      album: typeof album === 'string' ? album : '',
      cover: typeof cover === 'string' ? cover : '',
      duration:
        typeof duration === 'number' && Number.isFinite(duration) && duration > 0 ? duration : 0,
    })
  }
  return songs
}

export function useFavorites(
  api: FavoritesApi,
  status: Ref<Status>,
  error: Ref<string>,
  handleSessionError: (cause: unknown) => boolean,
) {
  // Existing storage belongs to this device, not to whoever signs in next.
  const local = reactive(
    new Set(
      stored('hw-music.favorites').filter(
        (id): id is string => typeof id === 'string' && !!id.trim(),
      ),
    ),
  )
  const guest = reactive(savedSongs())
  const cloud = ref(new Map<string, Hit>())
  const pending = reactive(new Set<string>())
  const loading = ref(false)
  const ready = ref(false)
  const session = computed(() => (status.value.loggedIn ? status.value.sessionVersion : null))
  const online = computed(() =>
    session.value === null
      ? [...guest.values()].filter((s) => local.has('hw:' + s.id))
      : [...cloud.value.values()],
  )
  const busy = computed(() => loading.value || pending.size > 0)
  let generation = 0
  let lastError = ''

  function isLiked(s: Song) {
    if (!s.online) return local.has(s.id)
    return session.value === null ? local.has('hw:' + s.id) : cloud.value.has(s.id)
  }
  function favoriteDisabled(s: Song) {
    return (
      s.online &&
      (status.value.pending ||
        loading.value ||
        pending.has(s.id) ||
        (session.value !== null && !ready.value))
    )
  }
  async function refreshFavorites() {
    const version = session.value
    if (version === null || busy.value) return
    const current = generation
    if (error.value === lastError) error.value = ''
    loading.value = true
    const rows = new Map<string, Hit>()
    try {
      let offset = 0
      while (true) {
        const page = await api.favorites(offset, version)
        if (current !== generation) return
        for (const song of page.songs) rows.set(song.id, song)
        if (!page.more) break
        if (page.next <= offset) throw new Error('收藏分页位置无效。')
        offset = page.next
      }
      cloud.value = rows
      ready.value = true
    } catch (e) {
      if (current === generation && !handleSessionError(e)) {
        lastError = '未能刷新帐号收藏：' + (e instanceof Error ? e.message : '请稍后重试。')
        error.value = lastError
      }
    } finally {
      if (current === generation) loading.value = false
    }
  }
  watch(
    session,
    (_, __, onCleanup) => {
      onCleanup(() => {
        ++generation
        pending.clear()
        cloud.value.clear()
        ready.value = false
        loading.value = false
      })
      void refreshFavorites()
    },
    { immediate: true, flush: 'sync' },
  )

  async function favorite(s: Song) {
    if (favoriteDisabled(s)) return
    const liked = !isLiked(s)
    const version = session.value
    const { id: songID, name, artist, album, cover, duration } = s
    const row = s.online && liked ? { id: songID, name, artist, album, cover, duration } : null
    if (error.value === lastError) error.value = ''
    if (s.online && version !== null) {
      const current = generation
      pending.add(s.id)
      try {
        await api.setFavorite(s.id, liked, version)
        if (current !== generation) return
        if (row) cloud.value.set(s.id, row)
        else cloud.value.delete(s.id)
      } catch (e) {
        if (current === generation && !handleSessionError(e)) {
          lastError =
            (liked ? '收藏失败：' : '取消收藏失败：') +
            (e instanceof Error ? e.message : '请刷新后重试。')
          error.value = lastError
        }
      } finally {
        if (current === generation) pending.delete(s.id)
      }
      return
    }
    const id = s.online ? 'hw:' + s.id : s.id
    if (liked) local.add(id)
    else local.delete(id)
    if (s.online) {
      if (row) guest.set(s.id, row)
      else guest.delete(s.id)
    }
    try {
      if (s.online)
        localStorage.setItem('hw-music.saved-online', JSON.stringify([...guest.values()]))
      localStorage.setItem('hw-music.favorites', JSON.stringify([...local]))
    } catch {
      error.value = '本机收藏未能保存，本次更改仅在当前会话中有效。'
    }
  }
  return { online, isLiked, favorite, favoriteDisabled, refreshFavorites, loading, busy, ready }
}
