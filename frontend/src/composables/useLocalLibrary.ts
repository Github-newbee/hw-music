import { onMounted, onUnmounted, ref } from 'vue'
import type { Hit } from '../api/desktop'
import { importLocalSong, listLocalSongs } from '../music/localLibrary'
import type { Song } from './usePlayer'

export function useLocalLibrary() {
  const imported = ref<Song[]>([])
  const libraryBusy = ref(true)
  const libraryMessage = ref('')
  let disposed = false
  const asSong = (song: Hit): Song => ({ ...song, online: false, lines: [] })

  onMounted(async () => {
    try {
      imported.value = (await listLocalSongs()).map(asSong)
    } catch {
      libraryMessage.value = '无法读取本地曲库，请检查本机存储后重新打开播放器。'
    } finally {
      libraryBusy.value = false
    }
  })
  onUnmounted(() => {
    disposed = true
  })

  async function importFiles(files: FileList) {
    if (!files.length || libraryBusy.value) return
    libraryBusy.value = true
    let added = 0,
      duplicates = 0,
      failed = 0
    let firstError = ''
    try {
      for (let i = 0; i < files.length; i++) {
        const file = files[i]!
        if (disposed) return
        libraryMessage.value = `正在导入：${file.name}`
        try {
          const result = await importLocalSong(file)
          if (result.added) {
            imported.value.push(asSong(result.song))
            added++
          } else {
            duplicates++
            if (!imported.value.some((s) => s.id === result.song.id))
              imported.value.push(asSong(result.song))
          }
        } catch (cause) {
          failed++
          if (!firstError)
            firstError = `${file.name}：${cause instanceof Error ? cause.message : '导入失败。'}`
        }
      }
      const summary = [`已导入 ${added} 首`]
      if (duplicates) summary.push(`${duplicates} 首已在曲库中`)
      if (failed) summary.push(`${failed} 首未导入`)
      libraryMessage.value = summary.join('，') + '。' + firstError
    } finally {
      libraryBusy.value = false
    }
  }
  return { imported, libraryBusy, libraryMessage, importFiles }
}
