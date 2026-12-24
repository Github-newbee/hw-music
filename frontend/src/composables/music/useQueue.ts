import { ref, type Ref } from 'vue'
import { shuffleStep, type ShufflePosition } from '../../music/shuffle'
import type { Song } from '../usePlayer'

export function useQueue(track: Ref<Song>, library: Readonly<Ref<Song[]>>) {
  let songs = [...library.value]
  let shufflePosition: ShufflePosition | undefined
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

  function isCurrent(song: Song) {
    return song.online === track.value.online && song.id === track.value.id
  }

  function next(direction: number) {
    const pos = songs.findIndex(isCurrent)
    if (pos < 0) return
    const length = songs.length
    const position = shuffle.value
      ? shuffleStep(length, pos, direction, shufflePosition)
      : undefined
    const index = position ? position.order[position.cursor]! : (pos + direction + length) % length
    return { song: songs[index]!, playlist: songs, position }
  }

  // Only commit the queue and shuffle cursor after the selected song resolves.
  function commit(song: Song, playlist?: Song[], position?: ShufflePosition) {
    if (playlist !== songs) {
      if (playlist) songs = [...playlist]
      else if (song.online !== track.value.online) songs = song.online ? [] : [...library.value]
      if (!songs.some((s) => s.online === song.online && s.id === song.id)) songs.push(song)
    }
    shufflePosition = shuffle.value ? position : undefined
    track.value = song
  }

  function removeOnline() {
    shufflePosition = undefined
    songs = track.value.online ? [...library.value] : songs.filter((song) => !song.online)
  }

  return { shuffle, toggleMode, isCurrent, next, commit, removeOnline }
}
