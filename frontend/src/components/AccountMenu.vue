<script setup lang="ts">
import { LogOut, ScanLine, UserRound } from 'lucide-vue-next'
import { ref } from 'vue'

defineProps<{ busy: boolean; canReauthorize: boolean }>()
const emit = defineEmits<{ logout: []; reauthorize: [] }>()
const panel = ref<HTMLElement>()

function leaveMenu(event: PointerEvent) {
  if (event.pointerType === 'mouse' && !panel.value?.matches(':focus-within')) {
    panel.value?.hidePopover()
  }
}

function leaveFocus(event: FocusEvent) {
  if (!(event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null)) {
    panel.value?.hidePopover()
  }
}

function reauthorize() {
  panel.value?.hidePopover()
  emit('reauthorize')
}

function logout() {
  panel.value?.hidePopover()
  emit('logout')
}
</script>

<template>
  <div
    class="ml-auto shrink-0 [--app-region:no-drag]"
    @pointerenter="$event.pointerType === 'mouse' && panel?.showPopover()"
    @pointerleave="leaveMenu"
    @focusout="leaveFocus"
  >
    <button
      type="button"
      aria-label="账号菜单"
      popovertarget="account-menu"
      popovertargetaction="show"
      class="group grid size-9 place-items-center rounded-full [anchor-name:--account-avatar]"
    >
      <span
        class="grid size-8 place-items-center rounded-full bg-accent text-canvas group-hover:bg-ink"
      >
        <UserRound aria-hidden="true" class="size-5" />
      </span>
    </button>
    <div
      id="account-menu"
      ref="panel"
      popover="auto"
      class="fixed inset-auto top-[anchor(bottom)] right-[anchor(right)] m-0 overflow-visible bg-transparent pt-1 [--app-region:no-drag] [position-anchor:--account-avatar]"
    >
      <div class="w-40 rounded-md bg-neutral-800 p-1 shadow-lg">
        <button
          v-if="canReauthorize"
          type="button"
          class="flex min-h-10 w-full items-center gap-2.5 rounded-sm px-3 text-left text-sm font-medium text-white hover:bg-white/8 focus-visible:bg-white/8"
          :disabled="busy"
          @click="reauthorize"
        >
          <ScanLine aria-hidden="true" class="size-4" />
          重新扫码
        </button>
        <button
          type="button"
          class="flex min-h-10 w-full items-center gap-2.5 rounded-sm px-3 text-left text-sm font-medium text-red-400 hover:bg-white/8 focus-visible:bg-white/8"
          :disabled="busy"
          @click="logout"
        >
          <LogOut aria-hidden="true" class="size-4" />
          退出登录
        </button>
      </div>
    </div>
  </div>
</template>
