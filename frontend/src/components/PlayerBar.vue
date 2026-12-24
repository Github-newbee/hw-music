<script setup lang="ts">
import {
  Disc3,
  MoveDiagonal,
  Pause,
  Play,
  Repeat2,
  Shuffle,
  SkipBack,
  SkipForward,
  Volume2,
  VolumeX,
} from 'lucide-vue-next'
import { computed } from 'vue'
import type { Song } from '../composables/usePlayer'
import PlayerButton from './PlayerButton.vue'
import TrackButton from './TrackButton.vue'

const muted = defineModel<boolean>('muted', { required: true })
const volume = defineModel<number>('volume', { required: true })
const props = defineProps<{
  track: Song
  time: number
  duration: number
  playing: boolean
  resolving: boolean
  shuffle: boolean
  lyricsVisible: boolean
  lyricsPending: boolean
  formatTime: (seconds: number) => string
}>()
const emit = defineEmits<{
  seek: [seconds: number]
  openLyrics: []
  step: [direction: number]
  toggle: []
  toggleWindow: []
  toggleMode: []
}>()

const windowLabel = computed(() => (props.lyricsVisible ? '关闭桌面歌词' : '显示桌面歌词'))
const modeLabel = computed(() => (props.shuffle ? '随机播放' : '列表循环'))
const elapsed = computed(() => props.formatTime(props.time))
const total = computed(() => props.formatTime(props.duration))
const progressLabel = computed(
  () => `${elapsed.value.padStart(5, '0')} / ${total.value.padStart(5, '0')}`,
)
</script>

<template>
  <footer
    class="relative col-span-full grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center bg-inherit px-6 compact:px-4 max-[590px]:px-2"
  >
    <div class="group absolute inset-x-0 -top-3 z-10 flex h-6 items-center">
      <progress
        aria-hidden="true"
        class="pointer-events-none h-0.5 w-full appearance-none group-hover:h-1.5 group-active:h-1.5 group-has-focus-visible:h-1.5 motion-safe:transition-[height] [&::-webkit-progress-bar]:bg-white/20 [&::-webkit-progress-value]:bg-ink"
        :max="duration || 1"
        :value="time"
      ></progress>
      <input
        class="absolute inset-0 size-full cursor-pointer appearance-none bg-transparent focus-visible:outline-offset-0! [&::-webkit-slider-thumb]:size-3.5 [&::-webkit-slider-thumb]:scale-50 [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-white [&::-webkit-slider-thumb]:opacity-0 motion-safe:[&::-webkit-slider-thumb]:transition-[scale,opacity] [&:is(:hover,:active,:focus-visible)::-webkit-slider-thumb]:scale-100 [&:is(:hover,:active,:focus-visible)::-webkit-slider-thumb]:opacity-100"
        type="range"
        aria-label="播放进度"
        :aria-valuetext="progressLabel"
        min="0"
        :max="duration"
        step=".05"
        :value="time"
        @input="emit('seek', Number(($event.target as HTMLInputElement).value))"
      />
      <span
        aria-hidden="true"
        :data-progress="`${duration > 0 ? (time / duration) * 100 : 0}%`"
        class="pointer-events-none absolute bottom-full left-[clamp(3.5rem,attr(data-progress_type(<percentage>),0%),100%_-_3.5rem)] -translate-x-1/2 rounded bg-neutral-800 px-3 py-1.5 text-xs font-medium whitespace-nowrap text-white tabular-nums opacity-0 group-hover:opacity-100 group-active:opacity-100 group-has-focus-visible:opacity-100 motion-safe:transition-opacity"
      >
        {{ progressLabel }}
      </span>
    </div>
    <TrackButton
      :song="track"
      compact
      class="group max-w-full justify-self-start"
      :aria-label="'正在播放：' + track.name + '，查看歌词'"
      title="查看歌词"
      @click="emit('openLyrics')"
    >
      <span class="relative grid size-10 shrink-0 place-items-center overflow-hidden rounded">
        <img
          v-if="track.cover"
          class="size-full object-cover"
          :src="track.cover"
          referrerpolicy="no-referrer"
          alt=""
        />
        <Disc3 v-else class="size-7" />
        <span
          aria-hidden="true"
          class="pointer-events-none absolute inset-0 grid place-items-center bg-black/50 text-white opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100 motion-safe:transition-opacity"
        >
          <MoveDiagonal class="size-5" />
        </span>
      </span>
    </TrackButton>
    <div class="flex items-center gap-3 compact:gap-1">
      <PlayerButton variant="icon" aria-label="上一首" @click="emit('step', -1)">
        <SkipBack class="w-[17px] fill-current" />
      </PlayerButton>
      <button
        class="grid h-11 w-20 place-items-center rounded-full bg-white/12 text-ink hover:bg-white/20 disabled:opacity-70 compact:h-10 compact:w-16 [&>svg]:size-5 [&>svg]:fill-current"
        :disabled="resolving"
        :aria-label="playing ? '暂停' : '播放'"
        @click="emit('toggle')"
      >
        <Pause v-if="playing" /><Play v-else />
      </button>
      <PlayerButton variant="icon" aria-label="下一首" @click="emit('step', 1)">
        <SkipForward class="w-[17px] fill-current" />
      </PlayerButton>
    </div>
    <div
      class="flex items-center justify-self-end gap-2"
      @keydown.m.exact.prevent="!$event.repeat && (muted = !muted)"
    >
      <span class="text-xs text-muted tabular-nums max-[540px]:hidden">
        {{ elapsed }} / {{ total }}
      </span>
      <PlayerButton
        variant="icon"
        class="font-semibold"
        :title="windowLabel"
        :aria-label="windowLabel"
        :aria-pressed="lyricsVisible"
        :disabled="lyricsPending"
        @click="emit('toggleWindow')"
      >
        词
      </PlayerButton>
      <PlayerButton
        variant="icon"
        :title="modeLabel"
        :aria-label="modeLabel + '，切换播放模式'"
        @click="emit('toggleMode')"
      >
        <Shuffle v-if="shuffle" class="size-[18px]" /><Repeat2 v-else class="size-[18px]" />
      </PlayerButton>
      <PlayerButton
        variant="icon"
        class="[interest-delay-start:0s]"
        aria-label="音量设置"
        aria-keyshortcuts="M"
        :title="muted ? '音量设置（右键取消静音）' : '音量设置（右键静音）'"
        interestfor="volume-panel"
        popovertarget="volume-panel"
        popovertargetaction="show"
        @contextmenu.prevent="muted = !muted"
      >
        <VolumeX v-if="muted" class="w-5" /><Volume2 v-else class="w-5" />
      </PlayerButton>
      <div
        id="volume-panel"
        popover="auto"
        class="fixed inset-auto right-[anchor(right)] bottom-[calc(anchor(top)+3px)] m-0 w-10 rounded-xl bg-neutral-700/90 py-4 [position-anchor:auto]"
      >
        <span
          aria-hidden="true"
          class="block text-center text-xs/4 font-medium text-white tabular-nums select-none"
        >
          {{ volume }}%
        </span>
        <div class="relative mt-1.5 h-37">
          <progress
            aria-hidden="true"
            :value="volume"
            max="100"
            class="pointer-events-none absolute top-1.5 left-1/2 h-34 w-1 -translate-x-1/2 appearance-none overflow-hidden rounded-full [direction:rtl] [writing-mode:vertical-lr] [&::-webkit-progress-bar]:bg-black/35 [&::-webkit-progress-value]:bg-accent"
          ></progress>
          <input
            id="volume-slider"
            v-model.number="volume"
            type="range"
            min="0"
            max="100"
            aria-label="音量"
            aria-orientation="vertical"
            aria-keyshortcuts="M"
            :aria-valuetext="`${volume}%`"
            class="absolute inset-0 h-full w-full cursor-pointer appearance-none rounded-lg bg-transparent [direction:rtl] [writing-mode:vertical-lr] focus-visible:outline-offset-0! [&::-webkit-slider-thumb]:size-3 [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-white"
          />
        </div>
      </div>
    </div>
  </footer>
</template>
