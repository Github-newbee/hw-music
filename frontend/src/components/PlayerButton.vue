<script setup lang="ts">
defineProps<{ variant: 'icon' | 'pill' }>()
</script>

<template>
  <button
    :class="
      variant === 'icon'
        ? 'grid size-10 shrink-0 place-items-center rounded-full text-muted hover:bg-white/8 hover:text-white aria-pressed:bg-white/12 aria-pressed:text-accent disabled:opacity-45 aria-pressed:[&>svg]:fill-current'
        : 'shrink-0 rounded-full bg-black/20 px-4 py-2 text-[13px] font-semibold text-ink hover:bg-black/30 disabled:cursor-wait disabled:opacity-70'
    "
  >
    <slot />
  </button>
</template>
