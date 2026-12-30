import { ref, watchEffect, type Ref } from 'vue'

export function usePlaybackClock(
  audio: Ref<HTMLAudioElement | undefined>,
  time: Ref<number>,
  nextLine: () => number | null | undefined,
) {
  const playing = ref(false)
  const rate = ref(0)

  watchEffect((onCleanup) => {
    const media = audio.value
    if (!media) return
    const sample = () => {
      const running = !media.paused && !media.ended
      const advancing =
        running && !media.seeking && !media.error && media.readyState >= media.HAVE_FUTURE_DATA
      time.value = media.currentTime
      playing.value = running
      rate.value = advancing ? media.playbackRate : 0
    }
    const listeners = new AbortController()
    for (const event of [
      'timeupdate',
      'playing',
      'play',
      'pause',
      'waiting',
      'seeking',
      'seeked',
      'ratechange',
      'durationchange',
      'emptied',
      'ended',
      'error',
    ]) {
      media.addEventListener(event, sample, { signal: listeners.signal })
    }
    onCleanup(() => listeners.abort())
    sample()
  })

  // A line can begin between timeupdate events. Recheck the audio itself at the boundary.
  watchEffect((onCleanup) => {
    const media = audio.value
    if (!media || rate.value <= 0) return
    const next = nextLine()
    if (next == null) return
    const delay = ((next - time.value) * 1000) / rate.value
    const timer = setTimeout(
      () => {
        time.value = media.currentTime
      },
      Math.max(16, delay),
    )
    onCleanup(() => clearTimeout(timer))
  })

  return { playing, rate }
}
