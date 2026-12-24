<script setup lang="ts">
import { Heart, ListPlus } from 'lucide-vue-next'
import { ref } from 'vue'
import type { Song } from '../composables/usePlayer'
import { localAudioAccept } from '../music/localLibrary'
import PlayerButton from './PlayerButton.vue'
import TrackButton from './TrackButton.vue'

const props = defineProps<{
  songs: Song[]
  searching: boolean
  loading: boolean
  searchError: string
  more: boolean
  libraryBusy: boolean
  libraryMessage: string
  importFiles: (files: FileList) => Promise<void>
  isLiked: (song: Song) => boolean
  favoriteDisabled: (song: Song) => boolean
  formatTime: (seconds: number) => string
}>()
const emit = defineEmits<{
  play: [song: Song, playlist: Song[]]
  favorite: [song: Song]
  loadMore: []
}>()

const filePicker = ref<HTMLInputElement>()
async function importSelection(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  if (input.files) await props.importFiles(input.files)
  input.value = ''
}
</script>

<template>
  <section
    class="min-h-0 flex-1 overflow-auto px-[clamp(24px,7vw,100px)] py-[5vh] [&>p]:mt-3 [&>p]:text-[13px] [&>p]:text-muted"
  >
    <div class="mb-[23px] flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-[30px] font-bold">{{ searching ? '搜索结果' : '本地曲库' }}</h1>
      <template v-if="!searching">
        <input
          ref="filePicker"
          type="file"
          multiple
          hidden
          :accept="localAudioAccept"
          @change="importSelection"
        />
        <PlayerButton
          variant="pill"
          class="inline-flex items-center gap-2"
          :disabled="libraryBusy"
          @click="filePicker?.click()"
        >
          <ListPlus class="size-4" aria-hidden="true" />导入歌曲
        </PlayerButton>
      </template>
    </div>
    <p v-if="!searching && libraryMessage" role="status" class="mb-3 wrap-anywhere">
      {{ libraryMessage }}
    </p>
    <div
      v-for="song in songs"
      :key="(song.online ? 'hw:' : '') + song.id"
      class="flex items-center gap-3.5 border-b border-white/9 py-2"
    >
      <TrackButton :song="song" class="flex-1" @click="emit('play', song, songs)" />
      <span class="text-xs text-muted tabular-nums">{{
        song.duration ? formatTime(song.duration) : ''
      }}</span>
      <PlayerButton
        variant="icon"
        :aria-label="'收藏' + song.name"
        :aria-pressed="isLiked(song)"
        :disabled="favoriteDisabled(song)"
        @click="emit('favorite', song)"
      >
        <Heart class="w-5" />
      </PlayerButton>
    </div>
    <p v-if="searching && loading" role="status">正在搜索华为音乐…</p>
    <p v-else-if="searching && searchError" role="alert">
      {{ searchError }}
      <button class="ml-2 text-ink underline underline-offset-4" @click="emit('loadMore')">
        重试
      </button>
    </p>
    <PlayerButton
      v-else-if="searching && more"
      variant="pill"
      class="mt-4"
      @click="emit('loadMore')"
    >
      更多结果
    </PlayerButton>
    <p v-else-if="!songs.length">
      {{ searching ? '没有找到匹配的歌曲。' : '点歌曲旁的爱心，就能在这里找到它。' }}
    </p>
  </section>
</template>
