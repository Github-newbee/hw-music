import type { Hit } from '../api/desktop'

const extensions = ['.mp3', '.m4a', '.aac', '.flac', '.wav', '.ogg', '.oga', '.opus', '.weba']
export const localAudioAccept = extensions.join(',')
type ImportResult = { song: Hit; added: boolean }

function result<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  })
}

async function withLibrary<T>(use: (db: IDBDatabase) => Promise<T>): Promise<T> {
  let db: IDBDatabase | undefined
  try {
    if (!globalThis.indexedDB) throw new Error('当前环境不支持本地音乐存储。')
    const open = indexedDB.open('hw-music.local-library', 1)
    open.onupgradeneeded = () => {
      open.result.createObjectStore('songs', { keyPath: 'id' })
      open.result.createObjectStore('audio')
    }
    db = await result(open)
    return await use(db)
  } catch (err) {
    if (!(err instanceof DOMException)) throw err
    throw new Error(
      err.name === 'QuotaExceededError' ? '本地存储空间不足。' : '无法访问本地音乐库。',
    )
  } finally {
    db?.close()
  }
}

async function probeDuration(file: File): Promise<number> {
  const audio = new Audio()
  const url = URL.createObjectURL(file)
  let timer: number | undefined
  try {
    return await new Promise<number>((resolve, reject) => {
      const fail = () => reject(new Error('无法读取音频，文件可能已损坏或编码不受支持。'))
      audio.onloadedmetadata = () => {
        if (Number.isFinite(audio.duration) && audio.duration > 0) resolve(audio.duration)
        else fail()
      }
      audio.onerror = fail
      timer = window.setTimeout(fail, 15000)
      audio.preload = 'metadata'
      audio.src = url
    })
  } finally {
    window.clearTimeout(timer)
    audio.onloadedmetadata = audio.onerror = null
    audio.removeAttribute('src')
    audio.load()
    URL.revokeObjectURL(url)
  }
}

export function listLocalSongs(): Promise<Hit[]> {
  return withLibrary((db) => result(db.transaction('songs').objectStore('songs').getAll()))
}

export async function importLocalSong(file: File): Promise<ImportResult> {
  const dot = file.name.lastIndexOf('.')
  if (
    dot < 0 ||
    !extensions.includes(file.name.slice(dot).toLowerCase()) ||
    file.type.startsWith('video/')
  )
    throw new Error('不支持这种音频文件格式。')
  if (!file.size) throw new Error('音频文件为空。')
  const id = `file:${file.name}:${file.size}:${file.lastModified}`
  return withLibrary(async (db) => {
    const existing: Hit | undefined = await result(
      db.transaction('songs').objectStore('songs').get(id),
    )
    if (existing) return { song: existing, added: false }
    const song: Hit = {
      id,
      name: file.name.slice(0, dot).trim() || file.name,
      artist: '本地音乐',
      album: '',
      cover: '',
      duration: await probeDuration(file),
    }
    return new Promise<ImportResult>((resolve, reject) => {
      const tx = db.transaction(['songs', 'audio'], 'readwrite')
      const songs = tx.objectStore('songs')
      let imported = { song, added: true }
      // Another import may have finished while we were reading the duration.
      const prior = songs.get(id)
      prior.onsuccess = () => {
        if (prior.result) imported = { song: prior.result, added: false }
        else {
          songs.add(song)
          tx.objectStore('audio').add(file, id)
        }
      }
      tx.oncomplete = () => resolve(imported)
      tx.onabort = () => reject(tx.error || new Error('未能保存本地音乐。'))
    })
  })
}

export function localAudio(id: string): Promise<Blob> {
  return withLibrary(async (db) => {
    const audio: Blob | undefined = await result(
      db.transaction('audio').objectStore('audio').get(id),
    )
    if (!audio) throw new Error('找不到这首歌的本地音频文件。')
    return audio
  })
}
