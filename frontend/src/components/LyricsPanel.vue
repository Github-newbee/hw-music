<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import type { LyricLine } from '../music/lyrics'

const props = defineProps<{
  lines: readonly LyricLine[]
  online: boolean
  activeLine: number
  lyricMessage: string
  preview: boolean
  duration: number
}>()
const emit = defineEmits<{ seek: [seconds: number] }>()

const lyricPanel = ref<HTMLElement>()
let resumeFollowAt = 0
function browseLyrics() {
  resumeFollowAt = performance.now() + 4500
}
function onLyricKey(event: KeyboardEvent) {
  if (['ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End', 'Tab'].includes(event.key))
    browseLyrics()
}
function followLine() {
  const panel = lyricPanel.value
  if (!panel || performance.now() < resumeFollowAt) return
  const line = panel.querySelector<HTMLElement>('[aria-current="true"]')
  panel.scrollTop = line ? line.offsetTop - (panel.clientHeight - line.offsetHeight) / 2 : 0
}
onMounted(followLine)
watch(
  [() => props.activeLine, () => props.lines],
  ([, lines], [, previousLines]) => {
    if (lines !== previousLines) resumeFollowAt = 0
    followLine()
  },
  { flush: 'post' },
)
</script>

<template>
  <section
    ref="lyricPanel"
    class="relative max-h-[60dvh] min-w-0 overflow-y-auto overscroll-y-contain rounded-sm px-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
    :class="
      lines.length > 0 &&
      '[mask-image:linear-gradient(to_bottom,black_65%,rgb(0_0_0/0.55))] forced-colors:[mask-image:none]'
    "
    :tabindex="lines.length ? 0 : undefined"
    :aria-label="lines.length ? '同步歌词' : '歌曲信息'"
    @wheel.passive="browseLyrics"
    @touchmove.passive="browseLyrics"
    @keydown="onLyricKey"
  >
    <div v-if="online || lyricMessage" class="wrap-anywhere">
      <p v-if="lyricMessage" class="text-lg font-semibold" role="status">
        {{ lyricMessage }}
      </p>
      <p v-if="online" class="mt-2 text-sm text-muted">
        华为音乐 · {{ preview ? '试听片段' : '在线播放' }}
      </p>
    </div>
    <component
      :is="second === null ? 'p' : 'button'"
      v-for="([second, text], i) in lines"
      :key="i"
      class="block w-full rounded-sm py-[.48em] text-left text-[clamp(1.3125rem,2.15vw,1.625rem)] leading-[1.42] font-medium whitespace-pre-line wrap-anywhere text-white/55 transition-colors duration-200 ease-out enabled:hover:text-white/90 focus-visible:text-white aria-[current=true]:font-semibold aria-[current=true]:text-white motion-reduce:transition-none"
      :aria-current="activeLine === i ? 'true' : undefined"
      :disabled="second !== null && preview && duration > 0 && second >= duration"
      @click="second !== null && emit('seek', second)"
    >
      {{ text }}
    </component>
  </section>
</template>
