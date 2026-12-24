import { computed, ref, watch } from 'vue'
import { desktop } from '../../api/desktop'
import type { Song } from '../usePlayer'
import { requestMessage } from './requestMessage'

export function useSearch() {
  const query = ref('')
  const searching = computed(() => !!query.value.trim())
  const hits = ref<Song[]>([])
  const loading = ref(false)
  const more = ref(false)
  const searchError = ref('')
  const ids = new Set<string>()
  let nextOffset = 0
  let generation = 0
  let request: AbortController | undefined

  async function fetchPage() {
    const version = generation
    request = new AbortController()
    loading.value = true
    searchError.value = ''
    try {
      const data = await desktop.search(query.value.trim(), nextOffset, request.signal)
      if (version !== generation) return
      for (const row of data.songs) {
        if (ids.has(row.id)) continue
        ids.add(row.id)
        hits.value.push({ ...row, online: true, lines: [] })
      }
      nextOffset = data.next
      more.value = data.more
    } catch (e) {
      if (version === generation) searchError.value = requestMessage(e)
    } finally {
      if (version === generation) {
        request = undefined
        loading.value = false
      }
    }
  }

  watch(
    query,
    (value, _, onCleanup) => {
      ids.clear()
      hits.value = []
      more.value = false
      nextOffset = 0
      searchError.value = ''
      loading.value = !!value.trim()
      if (!loading.value) return
      const timer = window.setTimeout(fetchPage, 350)
      onCleanup(() => {
        ++generation
        clearTimeout(timer)
        request?.abort()
        request = undefined
      })
    },
    { flush: 'sync' },
  )

  function loadMore() {
    if (!loading.value && searching.value) void fetchPage()
  }
  return { query, hits, searching, loading, more, searchError, loadMore }
}
