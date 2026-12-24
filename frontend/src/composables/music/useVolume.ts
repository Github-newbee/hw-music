import { computed, ref, watch } from 'vue'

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

export function useVolume() {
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
  return { muted, volume }
}
