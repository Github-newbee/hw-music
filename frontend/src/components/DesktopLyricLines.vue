<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { lyricPair, mediaTimeAt, type LyricsClock, type LyricsSheet } from '../music/desktopLyrics'
import { activeLineAt } from '../music/lyrics'

const props = defineProps<{ clock: LyricsClock; sheet: LyricsSheet; size: number; color: string }>()
const time = ref(0)
const active = computed(() => activeLineAt(props.sheet.lines, time.value))
const pair = computed(() =>
  lyricPair(
    props.sheet.lines,
    active.value,
    time.value,
    props.clock.duration,
    props.sheet.title,
    props.sheet.message,
  ),
)

let animation = 0
function paint() {
  const clock = props.clock
  time.value = mediaTimeAt(clock, performance.timeOrigin + performance.now())
  const timed = props.sheet.lines[0]?.[0] != null
  if (clock.rate > 0 && timed && (!clock.duration || time.value < clock.duration))
    animation = requestAnimationFrame(paint)
}
watch(
  [() => props.clock, () => props.sheet],
  () => {
    cancelAnimationFrame(animation)
    paint()
  },
  { immediate: true },
)

const line = ref<HTMLElement>()
const text = ref<HTMLElement>()
const viewportWidth = ref(0)
const textWidth = ref(0)
let observer: ResizeObserver
onMounted(() => {
  observer = new ResizeObserver((entries) => {
    for (const entry of entries) {
      if (entry.target === line.value) viewportWidth.value = entry.contentRect.width
      else textWidth.value = entry.contentRect.width
    }
  })
  observer.observe(line.value!)
  observer.observe(text.value!)
})
watch(
  [() => pair.value.progress, viewportWidth, textWidth],
  ([progress, viewport, width]) => {
    if (line.value && width > viewport)
      line.value.scrollLeft = Math.max(0, (width * progress) / 100 - viewport / 2)
  },
  { flush: 'post' },
)
onUnmounted(() => {
  cancelAnimationFrame(animation)
  observer.disconnect()
})
</script>

<template>
  <div
    :data-size="size"
    class="mt-2 space-y-1 text-center text-[length:attr(data-size_px)] leading-[1.35] font-bold drop-shadow-[0_1px_2px_#000]"
  >
    <p ref="line" class="overflow-hidden">
      <span
        ref="text"
        :data-progress="pair.progress + '%'"
        :data-color="color"
        class="mx-auto block w-max whitespace-pre bg-[linear-gradient(to_right,var(--lyric-color)_var(--progress),white_var(--progress))] bg-clip-text text-transparent [--lyric-color:attr(data-color_type(<color>))] [--progress:attr(data-progress_type(<percentage>))] forced-colors:text-[CanvasText]"
        >{{ pair.current }}</span
      >
    </p>
    <p class="truncate">{{ pair.next }}</p>
  </div>
</template>
