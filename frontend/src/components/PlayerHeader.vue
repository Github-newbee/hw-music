<script setup lang="ts">
import { Search, X } from 'lucide-vue-next'
import { computed } from 'vue'
import type { Status } from '../api/desktop'
import AccountMenu from './AccountMenu.vue'
import PlayerButton from './PlayerButton.vue'

const query = defineModel<string>('query', { required: true })
const props = defineProps<{ status: Status; accountBusy: boolean; canReauthorize: boolean }>()
const emit = defineEmits<{ login: []; logout: []; reauthorize: [] }>()

const loginLabel = computed(() => {
  if (props.status.restore === 'checking') return '正在验证登录…'
  if (props.status.restore === 'retry') return '重试验证'
  return props.status.pending ? '等待扫码确认…' : '扫码登录'
})
</script>

<template>
  <header
    class="flex min-h-[max(3rem,var(--mygo-titlebar-height,0px))] shrink-0 items-center gap-4 py-1.5 pr-[calc(var(--mygo-titlebar-inset-right,0px)+1rem)] pl-8 [--app-region:drag] compact:gap-2 compact:pl-4"
  >
    <div
      role="search"
      class="ml-auto flex h-8 w-64 min-w-0 items-center gap-2 rounded-lg bg-black/15 px-3 text-ink [--app-region:no-drag] focus-within:ring-1 focus-within:ring-accent"
    >
      <Search class="size-4 shrink-0" />
      <input
        v-model="query"
        class="w-full min-w-0 bg-transparent text-[13px] text-ink caret-accent outline-none placeholder:text-muted focus-visible:outline-none!"
        aria-label="搜索华为音乐"
        maxlength="80"
        placeholder="搜索歌曲或艺人"
        @keydown.esc="query = ''"
      />
      <button
        v-if="query"
        class="grid size-6 shrink-0 place-items-center rounded hover:bg-white/10"
        aria-label="清除搜索"
        @click="query = ''"
      >
        <X :size="15" />
      </button>
    </div>
    <AccountMenu
      v-if="status.loggedIn"
      :busy="accountBusy || status.pending"
      :can-reauthorize="canReauthorize"
      @reauthorize="emit('reauthorize')"
      @logout="emit('logout')"
    />
    <PlayerButton
      v-else
      variant="pill"
      class="ml-auto [--app-region:no-drag]"
      :disabled="status.pending || accountBusy"
      @click="emit('login')"
    >
      {{ loginLabel }}
    </PlayerButton>
    <PlayerButton
      v-if="status.restore === 'retry' && canReauthorize"
      :disabled="accountBusy"
      variant="pill"
      class="[--app-region:no-drag]"
      @click="emit('reauthorize')"
    >
      重新扫码
    </PlayerButton>
    <PlayerButton
      v-if="status.restore === 'retry'"
      :disabled="accountBusy || status.pending"
      variant="pill"
      class="[--app-region:no-drag]"
      @click="emit('logout')"
    >
      退出账号
    </PlayerButton>
  </header>
</template>
