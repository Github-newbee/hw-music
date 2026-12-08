import { onUnmounted, ref, watchEffect, type Ref } from 'vue'
import { desktop } from '../api/desktop'
import type { LyricsCommand, LyricsSheet, LyricsUpdate, UnlockRegion } from '../music/desktopLyrics'

export function useDesktopLyrics(
  sheet: () => LyricsSheet,
  audio: Ref<HTMLAudioElement | undefined>,
  resolving: Ref<boolean>,
  step: (direction: number) => void,
  toggle: () => void,
  report: (message: string) => void,
) {
  const visible = ref(false)
  const locked = ref(false)
  const pending = ref(false)
  let channel: BroadcastChannel | undefined

  function reset() {
    channel?.close()
    channel = undefined
    visible.value = false
    locked.value = false
  }
  const off = desktop.onLyricsClosed((name) => {
    if (name === channel?.name) reset()
  })
  function publishLyrics() {
    const { lines, title, message } = sheet()
    // Copy the Vue-backed rows into plain tuples for structured cloning.
    channel?.postMessage({
      type: 'lyrics',
      title,
      message,
      lines: lines.map(([s, text]) => [s, text]),
    } satisfies LyricsUpdate)
  }
  function publishClock() {
    const media = audio.value
    if (!media || !channel) return
    const playing = !media.paused && !media.ended
    const advancing =
      playing && !media.seeking && !media.error && media.readyState >= media.HAVE_FUTURE_DATA
    channel.postMessage({
      type: 'clock',
      time: media.currentTime,
      duration: Number.isFinite(media.duration) ? media.duration : 0,
      // Each WebView has its own performance.now() origin.
      sampledAt: performance.timeOrigin + performance.now(),
      rate: advancing ? media.playbackRate : 0,
      playing,
      resolving: resolving.value,
      locked: locked.value,
    } satisfies LyricsUpdate)
  }
  watchEffect(() => {
    if (visible.value) publishLyrics()
  })
  watchEffect((onCleanup) => {
    const media = audio.value
    if (!visible.value || !media) return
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
      media.addEventListener(event, publishClock, { signal: listeners.signal })
    }
    onCleanup(() => listeners.abort())
    publishClock()
  })

  async function update(action: 'open' | 'close' | 'lock' | 'unlock', region?: UnlockRegion) {
    if (pending.value) return
    pending.value = true
    try {
      if (action === 'open') {
        channel = new BroadcastChannel(crypto.randomUUID())
        channel.onmessage = ({ data }: MessageEvent<LyricsCommand>) => {
          if (data === 'ready') {
            publishLyrics()
            publishClock()
            return
          }
          if (typeof data === 'object' && data?.lock) {
            void update('lock', data.lock)
            return
          }
          if (locked.value) {
            if (data === 'unlock') void update('unlock')
            return
          }
          switch (data) {
            case 'previous':
              step(-1)
              break
            case 'next':
              step(1)
              break
            case 'toggle':
              if (!resolving.value) toggle()
              break
            case 'close':
              void update('close')
              break
          }
        }
      }
      if (!channel) return
      const name = channel.name
      await desktop.lyricsWindow(action, name, region)
      if (name !== channel?.name) return
      if (action === 'close') reset()
      else {
        visible.value = true
        locked.value = action === 'lock'
      }
    } catch (cause) {
      if (action === 'open') reset()
      report(cause instanceof Error ? cause.message : '桌面歌词操作失败，请重试。')
    } finally {
      pending.value = false
    }
  }
  onUnmounted(() => {
    off?.()
    if (channel) void desktop.lyricsWindow('close', channel.name).catch(() => {})
    reset()
  })
  return {
    visible,
    pending,
    toggleWindow: () => update(visible.value ? 'close' : 'open'),
  }
}
