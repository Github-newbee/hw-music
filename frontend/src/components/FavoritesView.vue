<script setup lang="ts">
import { AudioLines, Disc3, Ellipsis, Heart, Play, RefreshCw, UserRound } from 'lucide-vue-next'
import { computed } from 'vue'
import type { Song } from '../composables/usePlayer'

const props = defineProps<{
  songs: Song[]
  current: Song
  playing: boolean
  loggedIn: boolean
  loading: boolean
  busy: boolean
  ready: boolean
  favoriteDisabled: (song: Song) => boolean
  formatTime: (seconds: number) => string
}>()
const emit = defineEmits<{
  play: [song: Song, playlist: Song[]]
  remove: [song: Song]
  refresh: []
  library: []
}>()

function playFirst() {
  const first = props.songs[0]
  if (first) emit('play', first, props.songs)
}

const showDuration = computed(() => props.songs.some((song) => song.duration > 0))
const menuClass =
  'fixed inset-auto top-[anchor(bottom)] right-[anchor(right)] z-10 m-0 mt-1 min-w-32 rounded-lg border border-white/10 bg-neutral-800 p-1 text-sm text-white shadow-lg [position-anchor:auto] [position-try-fallbacks:flip-block]'
const menuItem = 'block w-full rounded-md px-3 py-2 text-left hover:bg-white/10'
</script>

<template>
  <section
    aria-labelledby="favorites-title"
    tabindex="0"
    class="@container min-h-0 flex-1 overflow-y-auto pt-4 pb-8 text-ink [--list-inset:1.5rem] [scrollbar-width:none] focus-visible:-outline-offset-2! compact:[--list-inset:1rem] [&>p]:px-(--list-inset)"
  >
    <div class="flex items-stretch gap-5 px-(--list-inset) @max-[460px]:gap-3">
      <div
        class="relative grid size-[clamp(112px,24cqw,200px)] shrink-0 place-items-center overflow-hidden rounded-lg bg-neutral-800"
      >
        <Disc3 v-if="songs.length" aria-hidden="true" class="size-1/3 text-neutral-500" />
        <Heart v-else aria-hidden="true" class="size-1/3 text-neutral-500" />
        <img
          v-if="songs[0]?.cover"
          :key="songs[0].cover"
          :src="songs[0].cover"
          :alt="songs[0].name + '的封面'"
          referrerpolicy="no-referrer"
          class="absolute inset-0 size-full object-cover"
          @error="($event.currentTarget as HTMLImageElement).hidden = true"
        />
      </div>
      <div class="flex min-w-0 flex-col items-start">
        <h1 id="favorites-title" class="text-xl leading-tight font-bold">我喜欢的音乐</h1>
        <p role="status" class="mt-3 flex items-center gap-1.5 text-xs text-muted">
          <UserRound aria-hidden="true" class="size-5 rounded-full bg-neutral-700 p-1" />
          <template v-if="!loggedIn">本地收藏</template>
          <template v-else-if="loading">正在刷新云端收藏…</template>
          <template v-else-if="!ready">云端收藏加载失败，请刷新</template>
          <template v-else-if="busy">正在同步收藏…</template>
          <template v-else>华为音乐已登录</template>
        </p>
        <div class="mt-auto flex flex-wrap items-center gap-4 pt-3 @max-[460px]:gap-1">
          <button
            class="flex h-8 items-center gap-1.5 rounded-lg bg-neutral-200 px-4 text-[13px] font-semibold text-neutral-950 hover:bg-white disabled:opacity-45"
            :disabled="!songs.length"
            @click="playFirst"
          >
            <Play aria-hidden="true" class="size-3.5 fill-current" />播放全部
            {{ songs.length }}
          </button>
          <button
            v-if="loggedIn"
            aria-label="刷新云端收藏"
            title="刷新云端收藏"
            :disabled="busy"
            class="grid size-8 place-items-center rounded-md text-muted hover:bg-white/10 hover:text-white disabled:opacity-45"
            @click="emit('refresh')"
          >
            <RefreshCw aria-hidden="true" class="size-4" />
          </button>
          <button
            aria-label="更多歌单操作"
            popovertarget="favorites-actions"
            class="grid size-8 place-items-center rounded-md text-muted hover:bg-white/10 hover:text-white"
          >
            <Ellipsis class="size-4" />
          </button>
          <div id="favorites-actions" popover="auto" :class="menuClass">
            <button
              :class="menuItem"
              popovertarget="favorites-actions"
              popovertargetaction="hide"
              @click="emit('library')"
            >
              本地曲库
            </button>
          </div>
        </div>
      </div>
    </div>

    <table
      v-if="songs.length"
      aria-label="收藏歌曲"
      class="mt-6 w-full table-fixed border-collapse text-left text-sm text-muted"
    >
      <thead class="h-9 text-xs">
        <tr class="[&>th]:font-normal">
          <th scope="col" class="w-[calc(var(--list-inset)+1.75rem)] pl-(--list-inset)">#</th>
          <th scope="col" class="w-12 @max-[460px]:w-8">
            <span class="sr-only">收藏</span>
          </th>
          <th scope="col">歌曲</th>
          <th scope="col" class="w-[23%] @max-[460px]:hidden">歌手</th>
          <th scope="col" class="w-[31%] @max-[620px]:hidden">专辑</th>
          <th v-if="showDuration" scope="col" class="w-14 text-right">时长</th>
          <th
            scope="col"
            class="w-[calc(var(--list-inset)+2.5rem)] @max-[460px]:w-[calc(var(--list-inset)+2rem)]"
          >
            <span class="sr-only">更多操作</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="(song, index) in songs"
          :key="(song.online ? 'hw:' : '') + song.id"
          :aria-current="
            song.id === current.id && song.online === current.online ? 'true' : undefined
          "
          class="h-12 hover:bg-white/5 focus-within:bg-white/5 aria-[current=true]:bg-white/5"
        >
          <td class="pl-(--list-inset) text-xs tabular-nums">
            <AudioLines
              v-if="playing && song.id === current.id && song.online === current.online"
              aria-label="正在播放"
              class="size-4 text-white"
            />
            <span v-else>{{ index + 1 }}</span>
          </td>
          <td>
            <button
              :aria-label="'取消收藏' + song.name"
              :disabled="favoriteDisabled(song)"
              class="grid size-8 place-items-center rounded-full text-[#ed245b] hover:bg-white/10 disabled:opacity-45"
              @click="emit('remove', song)"
            >
              <Heart aria-hidden="true" class="size-[18px] fill-current" />
            </button>
          </td>
          <td class="pr-3">
            <button
              :aria-label="'播放' + song.name"
              :title="song.name"
              class="block w-full rounded text-left text-white"
              @click="emit('play', song, songs)"
            >
              <span class="block truncate">{{ song.name }}</span>
              <span class="hidden truncate text-xs text-muted @max-[460px]:block">{{
                song.artist
              }}</span>
            </button>
          </td>
          <td class="truncate pr-3 @max-[460px]:hidden" :title="song.artist">
            {{ song.artist || '—' }}
          </td>
          <td class="truncate pr-3 @max-[620px]:hidden" :title="song.album">
            {{ song.album || '—' }}
          </td>
          <td v-if="showDuration" class="text-right tabular-nums">
            {{ song.duration > 0 ? formatTime(song.duration).padStart(5, '0') : '' }}
          </td>
          <td class="pr-(--list-inset)">
            <button
              :aria-label="song.name + '的更多操作'"
              :popovertarget="'favorite-actions-' + index"
              class="ml-auto grid size-8 place-items-center rounded-md hover:bg-white/10 hover:text-white"
            >
              <Ellipsis class="size-4" />
            </button>
            <div :id="'favorite-actions-' + index" popover="auto" :class="menuClass">
              <button
                :class="menuItem"
                :popovertarget="'favorite-actions-' + index"
                popovertargetaction="hide"
                @click="emit('play', song, songs)"
              >
                播放
              </button>
              <button
                :class="menuItem"
                :popovertarget="'favorite-actions-' + index"
                popovertargetaction="hide"
                :disabled="favoriteDisabled(song)"
                class="disabled:opacity-45"
                @click="emit('remove', song)"
              >
                取消收藏
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
    <p v-if="!songs.length && (!loggedIn || ready)" class="mt-6 text-sm text-muted">
      点歌曲旁的爱心，就能在这里找到它。
    </p>
  </section>
</template>
