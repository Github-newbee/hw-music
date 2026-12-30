<script setup lang="ts">
import { AudioLines, Disc3, Heart, Library } from 'lucide-vue-next'
import { nextTick, ref } from 'vue'
import FavoritesView from './components/FavoritesView.vue'
import LyricsPanel from './components/LyricsPanel.vue'
import PlayerBar from './components/PlayerBar.vue'
import PlayerButton from './components/PlayerButton.vue'
import PlayerHeader from './components/PlayerHeader.vue'
import PlayerNotice from './components/PlayerNotice.vue'
import TrackListView from './components/TrackListView.vue'
import TrackSlide from './components/TrackSlide.vue'
import { usePlayer } from './composables/usePlayer'
import { useSongTheme } from './composables/useSongTheme'
import { useDesktopLyrics } from './composables/useDesktopLyrics'
import { lyricPair } from './music/desktopLyrics'

const {
  page,
  query,
  visibleTracks,
  searching,
  loading,
  searchError,
  more,
  loadMore,
  showPlayer,
  navigate,
  favorite,
  isLiked,
  favoriteDisabled,
  refreshFavorites,
  favoritesLoading,
  favoritesBusy,
  favoritesReady,
  track,
  src,
  audio,
  time,
  duration,
  playing,
  rate,
  muted,
  volume,
  preview,
  resolving,
  error,
  select,
  step,
  stepDirection,
  shuffle,
  toggleMode,
  toggle,
  seek,
  activeLine,
  lyricMessage,
  libraryBusy,
  libraryMessage,
  importFiles,
  status,
  accountBusy,
  accountNotice,
  canReauthorize,
  account,
} = usePlayer()

const {
  visible: lyricsVisible,
  pending: lyricsPending,
  toggleWindow,
} = useDesktopLyrics(
  () => ({
    pair: lyricPair(
      track.value.lines,
      activeLine.value,
      duration.value,
      track.value.name,
      lyricMessage.value,
    ),
    time: time.value,
    duration: duration.value,
    rate: rate.value,
    playing: playing.value,
  }),
  resolving,
  step,
  toggle,
  (message) => {
    error.value = message
  },
)
const theme = useSongTheme(track)
const playerPage = ref<HTMLElement>()

async function openLyrics() {
  navigate('player')
  await nextTick()
  playerPage.value?.querySelector('[data-lyrics]')?.scrollIntoView({ block: 'nearest' })
}
function stamp(seconds: number) {
  const whole = Math.floor(seconds)
  return Math.floor(whole / 60) + ':' + String(whole % 60).padStart(2, '0')
}

const navButton =
  'flex min-h-10 w-full items-center gap-3 rounded-md px-3 text-left text-sm font-medium text-muted hover:bg-white/6 hover:text-white aria-[current=page]:bg-white/11 aria-[current=page]:font-semibold aria-[current=page]:text-white rail:justify-center rail:px-0 [&>svg]:size-[17px]'
</script>

<template>
  <div
    :data-base="theme.base"
    class="grid h-dvh grid-cols-[clamp(12rem,18.75vw,12.5rem)_minmax(0,1fr)] grid-rows-[minmax(0,1fr)_82px] bg-[color:attr(data-base_type(<color>),#3b4149)] leading-normal selection:bg-accent selection:text-neutral-900 motion-safe:transition-[background-color] motion-safe:duration-500 compact:grid-rows-[minmax(0,1fr)_64px] rail:grid-cols-[60px_minmax(0,1fr)] [&_button]:cursor-pointer [&_button:disabled]:cursor-wait [&_:focus-visible]:outline-2 [&_:focus-visible]:outline-offset-2 [&_:focus-visible]:outline-accent"
  >
    <aside
      class="flex min-h-0 min-w-0 flex-col overflow-x-hidden overflow-y-auto bg-inherit px-4 pb-6 whitespace-nowrap rail:items-center rail:px-2"
    >
      <div
        class="flex items-center gap-2.5 px-2 pt-11 text-[22px] font-bold tracking-[-.025em] whitespace-nowrap select-none [--app-region:drag] compact:pt-6 rail:px-0"
      >
        <img src="/brand-note.png" alt="" class="size-8 shrink-0 object-contain" />
        <span class="rail:sr-only">HW Music</span>
      </div>
      <nav class="mt-9 w-full compact:mt-6" aria-label="主要导航">
        <button
          :class="navButton"
          :aria-current="showPlayer ? 'page' : undefined"
          title="正在播放"
          @click="navigate('player')"
        >
          <AudioLines /><span class="rail:sr-only">正在播放</span>
        </button>
        <p class="mx-3 mt-9 mb-2 text-xs text-muted rail:sr-only">我的音乐</p>
        <div class="flex flex-col gap-y-2">
          <button
            :class="navButton"
            :aria-current="page === 'favorites' && !searching ? 'page' : undefined"
            title="我喜欢的音乐"
            class="rail:mt-5"
            @click="navigate('favorites')"
          >
            <Heart /><span class="rail:sr-only">我喜欢的音乐</span>
          </button>
          <button
            :class="navButton"
            :aria-current="page === 'library' && !searching ? 'page' : undefined"
            title="本地曲库"
            @click="navigate('library')"
          >
            <Library /><span class="rail:sr-only">本地曲库</span>
          </button>
        </div>
      </nav>
      <small
        class="mx-3 mt-auto flex items-center gap-2 pt-6 text-xs text-muted"
        :title="status.loggedIn ? '华为音乐已登录' : '游客试听'"
      >
        <i class="size-1.5 rounded-full" :class="status.loggedIn ? 'bg-accent' : 'bg-muted'"></i>
        <span class="rail:sr-only">{{ status.loggedIn ? '华为音乐已登录' : '游客试听' }}</span>
      </small>
    </aside>
    <main
      :data-top="theme.top"
      class="flex min-h-0 min-w-0 flex-col bg-linear-to-b/srgb from-[color:attr(data-top_type(<color>),#545e69)] to-transparent [--color-muted:#f0efed] motion-safe:transition-[--tw-gradient-from] motion-safe:duration-500"
    >
      <PlayerHeader
        v-model:query="query"
        :status="status"
        :account-busy="accountBusy"
        :can-reauthorize="canReauthorize"
        @login="account()"
        @logout="account(true)"
        @reauthorize="account(false, true)"
      />
      <TrackSlide v-if="showPlayer" :direction="stepDirection">
        <section
          :key="(track.online ? 'hw:' : '') + track.id"
          ref="playerPage"
          class="absolute inset-0 mx-auto grid w-full max-w-[1120px] grid-cols-[minmax(0,.97fr)_minmax(0,1fr)] content-center-safe items-center gap-[clamp(28px,5.2vw,78px)] overflow-auto px-[clamp(36px,8.8vw,128px)] pt-3 pb-8 compact:gap-7 compact:px-8 compact:pb-4 max-[590px]:grid-cols-1 max-[590px]:content-start max-[590px]:gap-6 max-[590px]:px-5"
          aria-label="播放页"
        >
          <article class="mx-auto w-full max-w-[min(420px,49dvh)] max-[590px]:max-w-72">
            <div
              class="relative grid aspect-square place-items-center overflow-hidden rounded-lg bg-[#22272e]"
            >
              <img
                v-if="track.cover"
                class="absolute inset-0 size-full object-cover"
                :src="track.cover"
                referrerpolicy="no-referrer"
                alt="专辑封面"
              /><Disc3 v-else class="size-[34%] text-muted" />
              <div
                v-if="!track.online && track.cover"
                class="absolute inset-x-0 top-0 px-[8%] pt-[8%] text-[#eef1f4]"
              >
                <em
                  class="block font-sleeve text-[clamp(26px,3.2vw,46px)] leading-none tracking-[-.025em]"
                >
                  Lunar Letters
                </em>
                <span class="mt-2 block text-[11px] tracking-[.18em]">{{ track.album }}</span>
              </div>
            </div>
            <div class="mt-6 flex items-start justify-between gap-3 compact:mt-3">
              <div class="min-w-0">
                <h1 class="text-[clamp(21px,2vw,30px)] leading-tight font-bold wrap-anywhere">
                  {{ track.name }}
                </h1>
                <p class="mt-1.5 text-[13px] wrap-anywhere text-muted">
                  {{ track.artist }}
                  <span v-if="track.album" class="mx-1">·</span>
                  {{ track.album }}
                </p>
              </div>
              <PlayerButton
                variant="icon"
                aria-label="收藏当前歌曲"
                :aria-pressed="isLiked(track)"
                :disabled="favoriteDisabled(track)"
                @click="favorite(track)"
              >
                <Heart class="size-[23px]" />
              </PlayerButton>
            </div>
          </article>
          <LyricsPanel
            data-lyrics
            :lines="track.lines"
            :online="track.online"
            :active-line="activeLine"
            :lyric-message="lyricMessage"
            :preview="preview"
            :duration="duration"
            @seek="seek"
          />
        </section>
      </TrackSlide>
      <FavoritesView
        v-else-if="page === 'favorites' && !searching"
        :songs="visibleTracks"
        :current="track"
        :playing="playing"
        :logged-in="status.loggedIn"
        :loading="favoritesLoading"
        :busy="favoritesBusy"
        :ready="favoritesReady"
        :favorite-disabled="favoriteDisabled"
        :format-time="stamp"
        @refresh="refreshFavorites"
        @play="select"
        @remove="favorite"
        @library="navigate('library')"
      />
      <TrackListView
        v-else
        :songs="visibleTracks"
        :searching="searching"
        :loading="loading"
        :search-error="searchError"
        :more="more"
        :library-busy="libraryBusy"
        :library-message="libraryMessage"
        :import-files="importFiles"
        :is-liked="isLiked"
        :favorite-disabled="favoriteDisabled"
        :format-time="stamp"
        @play="select"
        @favorite="favorite"
        @load-more="loadMore"
      />
    </main>
    <PlayerBar
      v-model:muted="muted"
      v-model:volume="volume"
      :track="track"
      :time="time"
      :duration="duration"
      :playing="playing"
      :resolving="resolving"
      :shuffle="shuffle"
      :lyrics-visible="lyricsVisible"
      :lyrics-pending="lyricsPending"
      :format-time="stamp"
      @seek="seek"
      @open-lyrics="openLyrics"
      @step="step"
      @toggle="toggle"
      @toggle-window="toggleWindow"
      @toggle-mode="toggleMode"
    />
    <div
      class="pointer-events-none absolute right-5 bottom-[94px] z-20 flex max-w-[min(540px,86vw)] flex-col items-end gap-2 compact:bottom-[76px]"
    >
      <PlayerNotice v-if="accountNotice" :message="accountNotice" @close="accountNotice = ''">
        <PlayerButton
          v-if="canReauthorize && status.loggedIn"
          variant="pill"
          :disabled="accountBusy"
          @click="account(false, true)"
        >
          重新扫码
        </PlayerButton>
      </PlayerNotice>
      <PlayerNotice v-if="error" alert :message="error" @close="error = ''" />
    </div>
    <audio
      ref="audio"
      :src="src"
      :volume="volume / 100"
      :muted="muted"
      preload="auto"
      @loadedmetadata="
        duration = Number.isFinite(audio?.duration) ? audio!.duration : track.duration
      "
      @ended="!resolving && step(1)"
      @error="error = '音频加载失败，请点播放重新获取资源。'"
    />
  </div>
</template>
