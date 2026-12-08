<script setup lang="ts">
import {
  Check,
  LockKeyhole,
  LockKeyholeOpen,
  Pause,
  Play,
  Settings,
  SkipBack,
  SkipForward,
  X,
} from 'lucide-vue-next'
import { onUnmounted, ref, shallowRef, watch } from 'vue'
import { desktop } from '../api/desktop'
import type { LyricsClock, LyricsCommand, LyricsSheet, LyricsUpdate } from '../music/desktopLyrics'
import DesktopLyricLines from './DesktopLyricLines.vue'

const props = defineProps<{ channel: string }>()
const channel = new BroadcastChannel(props.channel)
const frame = shallowRef<LyricsClock>()
const sheet = shallowRef<LyricsSheet>()
channel.onmessage = ({ data }: MessageEvent<LyricsUpdate>) => {
  if (data.type === 'lyrics') sheet.value = data
  else frame.value = data
}
function send(command: LyricsCommand) {
  channel.postMessage(command)
}
const lockButton = ref<HTMLButtonElement>()
const hoveringLockedPanel = ref(false)
const offHover = desktop.onLyricsHover((inside) => {
  hoveringLockedPanel.value = inside
})
function sendLockRegion() {
  const rect = lockButton.value?.getBoundingClientRect()
  if (!rect || !innerWidth || !innerHeight) return
  send({
    lock: {
      left: rect.left / innerWidth,
      right: rect.right / innerWidth,
      top: rect.top / innerHeight,
      bottom: rect.bottom / innerHeight,
    },
  })
}
function toggleLock() {
  if (frame.value?.locked) send('unlock')
  else {
    hoveringLockedPanel.value = false
    sendLockRegion()
  }
}
function onResize() {
  if (frame.value?.locked) sendLockRegion()
}
window.addEventListener('resize', onResize)
send('ready')
onUnmounted(() => {
  window.removeEventListener('resize', onResize)
  offHover?.()
  channel.close()
})

const sizes = [20, 24, 28, 32, 36, 40]
const colors = [
  { name: '薄荷绿', value: '#84f39c' },
  { name: '天蓝', value: '#8dd6ff' },
  { name: '金黄', value: '#ffd67d' },
  { name: '浅粉', value: '#ffacc6' },
  { name: '纯白', value: '#ffffff' },
]
const size = ref(24)
const color = ref(colors[0]!.value)
const settingsKey = 'hw-music.desktop-lyrics'
try {
  const saved = JSON.parse(localStorage.getItem(settingsKey) || 'null')
  if (sizes.includes(saved?.size)) size.value = saved.size
  if (colors.some((c) => c.value === saved?.color)) color.value = saved.color
} catch {
  /* 使用默认歌词样式。 */
}
watch([size, color], () => {
  try {
    localStorage.setItem(settingsKey, JSON.stringify({ size: size.value, color: color.value }))
  } catch {
    /* 本次窗口仍使用选中的样式。 */
  }
})
const button =
  'grid size-8 cursor-pointer place-items-center rounded-lg text-white/85 hover:bg-white/12 hover:text-white focus-visible:outline-2 focus-visible:outline-sky-300 disabled:opacity-40 [&>svg]:size-[18px]'
</script>

<template>
  <main
    class="h-dvh select-none overflow-hidden rounded-xl px-5 py-2 text-white"
    :class="!frame?.locked && 'bg-neutral-950/50 [--app-region:drag]'"
    aria-label="桌面歌词"
  >
    <header class="grid h-9 grid-cols-[1fr_auto_1fr] items-center">
      <div v-if="!frame?.locked" class="col-start-2 flex gap-3 [--app-region:no-drag]">
        <button :class="button" title="上一首" aria-label="上一首" @click="send('previous')">
          <SkipBack class="fill-current" />
        </button>
        <button
          :class="button"
          :title="frame?.playing ? '暂停' : '播放'"
          :aria-label="frame?.playing ? '暂停' : '播放'"
          :disabled="!frame || frame.resolving"
          @click="send('toggle')"
        >
          <Pause v-if="frame?.playing" class="fill-current" /><Play v-else class="fill-current" />
        </button>
        <button :class="button" title="下一首" aria-label="下一首" @click="send('next')">
          <SkipForward class="fill-current" />
        </button>
      </div>
      <div
        class="col-start-3 grid grid-cols-[repeat(3,2rem)] justify-self-end gap-1 [--app-region:no-drag]"
      >
        <button
          v-if="!frame?.locked"
          :class="button"
          title="歌词设置"
          aria-label="歌词设置"
          popovertarget="lyric-settings"
        >
          <Settings />
        </button>
        <button
          ref="lockButton"
          class="col-start-2 aria-pressed:text-white aria-pressed:drop-shadow-[0_1px_2px_#000] aria-pressed:hover:bg-transparent"
          :class="[button, frame?.locked && !hoveringLockedPanel && 'invisible']"
          :title="frame?.locked ? '解锁歌词' : '锁定歌词'"
          :aria-label="frame?.locked ? '解锁歌词' : '锁定歌词'"
          :aria-pressed="!!frame?.locked"
          @click="toggleLock"
        >
          <LockKeyhole v-if="frame?.locked" /><LockKeyholeOpen v-else />
        </button>
        <button
          v-if="!frame?.locked"
          :class="button"
          title="关闭桌面歌词"
          aria-label="关闭桌面歌词"
          @click="send('close')"
        >
          <X />
        </button>
      </div>
      <div
        v-if="!frame?.locked"
        id="lyric-settings"
        popover="auto"
        class="absolute inset-auto top-11 right-4 m-0 rounded-xl bg-neutral-800 px-4 py-3 text-xs text-white shadow-lg [--app-region:no-drag]"
      >
        <fieldset>
          <legend class="mb-1 text-white/75">字体大小</legend>
          <div class="flex gap-1">
            <label v-for="n in sizes" :key="n" class="cursor-pointer">
              <input v-model="size" class="peer sr-only" name="size" type="radio" :value="n" />
              <span
                class="grid size-7 place-items-center rounded-md tabular-nums hover:bg-white/10 peer-checked:bg-white peer-checked:font-bold peer-checked:text-black peer-focus-visible:outline-2 peer-focus-visible:outline-sky-300"
                >{{ n }}</span
              >
            </label>
          </div>
        </fieldset>
        <fieldset class="mt-2">
          <legend class="mb-1 text-white/75">文字颜色</legend>
          <div class="flex gap-2">
            <label v-for="c in colors" :key="c.value" class="cursor-pointer" :title="c.name">
              <input
                v-model="color"
                class="peer sr-only"
                name="color"
                type="radio"
                :value="c.value"
                :aria-label="c.name"
              />
              <span
                :data-color="c.value"
                class="grid size-6 place-items-center rounded-full bg-[color:attr(data-color_type(<color>))] text-neutral-900 peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-sky-300"
                ><Check v-if="color === c.value" :size="15" :stroke-width="3"
              /></span>
            </label>
          </div>
        </fieldset>
      </div>
    </header>
    <DesktopLyricLines
      v-if="frame && sheet"
      :clock="frame"
      :sheet="sheet"
      :size="size"
      :color="color"
    />
  </main>
</template>
