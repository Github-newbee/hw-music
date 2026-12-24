<script setup lang="ts">
import { X } from 'lucide-vue-next'

defineProps<{ message: string; alert?: boolean }>()
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <div
    class="pointer-events-auto flex max-w-full items-center gap-3 rounded-md px-4 py-2.5 text-sm text-white shadow-lg"
    :class="alert ? 'bg-[#663a37]' : 'bg-neutral-800'"
  >
    <p :role="alert ? 'alert' : 'status'" class="min-w-0 wrap-anywhere">{{ message }}</p>
    <slot />
    <button
      type="button"
      class="grid size-7 shrink-0 place-items-center rounded hover:bg-white/10"
      :aria-label="alert ? '关闭错误提示' : '关闭提示'"
      @click="emit('close')"
    >
      <X :size="16" />
    </button>
  </div>
</template>
