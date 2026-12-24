<script setup lang="ts">
import { onBeforeUnmount } from 'vue'

const props = defineProps<{ direction: number }>()
let slide: { direction: number; remaining: () => number; finish: () => void } | undefined

function leave(page: Element, done: () => void) {
  const { direction } = props
  // Reverse from the current position rather than jumping to the end of the last slide.
  const distance = slide && slide.direction === -direction ? 1 - slide.remaining() : 1
  slide?.finish()
  if (!direction || !distance || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    done()
    return
  }

  // Move both pages on one strip so the outgoing and incoming edges stay together.
  page.setAttribute('inert', '')
  page.classList.add(direction > 0 ? '-translate-y-full' : 'translate-y-full')
  const animation = page.parentElement!.animate(
    [{ transform: `translateY(${direction * distance * 100}%)` }, { transform: 'none' }],
    { duration: 520 * distance, easing: 'cubic-bezier(0.32, 0.65, 0.28, 1)' },
  )
  function finish() {
    animation.onfinish = null
    animation.cancel()
    slide = undefined
    done()
  }
  const remaining = () => distance * (1 - (animation.effect?.getComputedTiming().progress ?? 1))
  slide = { direction, remaining, finish }
  animation.onfinish = finish
}

onBeforeUnmount(() => slide?.finish())
</script>

<template>
  <div class="min-h-0 flex-1 overflow-clip">
    <div class="relative h-full">
      <Transition :css="false" @leave="leave">
        <slot />
      </Transition>
    </div>
  </div>
</template>
