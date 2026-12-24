import { computed, onUnmounted, ref, type Ref } from 'vue'
import { desktop, type Lyrics } from '../../api/desktop'
import { activeLineAt, parseLyrics } from '../../music/lyrics'
import type { Song } from '../usePlayer'

export function useLyrics(track: Ref<Song>, time: Ref<number>) {
  const lyricMessage = ref('')
  const activeLine = computed(() => activeLineAt(track.value.lines, time.value))
  let generation = 0

  async function loadLyrics(sources?: Lyrics) {
    const version = ++generation
    if (!sources) {
      lyricMessage.value = track.value.id.startsWith('file:') ? '暂无歌词' : ''
      return
    }
    lyricMessage.value = '正在加载歌词…'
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
      if (version !== generation) return
    }
    track.value = { ...track.value, lines }
    lyricMessage.value = lines.length ? '' : failed ? '歌词加载失败。' : '暂无歌词'
  }

  onUnmounted(() => {
    ++generation
  })
  return { lyricMessage, activeLine, loadLyrics }
}
