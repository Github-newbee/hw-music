<script setup lang="ts">
import { Disc3 } from 'lucide-vue-next'
import type { Song } from '../composables/usePlayer'

defineProps<{ song: Song; compact?: boolean }>()
</script>

<template>
  <button class="flex min-w-0 items-center gap-3 rounded-md p-1 text-left">
    <slot><Disc3 class="size-5 shrink-0 text-muted" /></slot>
    <span class="min-w-0" :class="compact && 'max-[470px]:sr-only'">
      <strong class="block truncate" :class="compact && 'text-sm'">{{ song.name }}</strong>
      <small class="mt-0.5 block truncate text-xs text-muted"
        >{{ song.artist
        }}<template v-if="!compact && song.album"> · {{ song.album }}</template></small
      >
    </span>
  </button>
</template>
