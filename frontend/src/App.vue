<script setup lang="ts">
import {
  AudioLines,
  Disc3,
  Heart,
  Library,
  ListPlus,
  MoveDiagonal,
  Search,
  Play,
  Pause,
  Repeat2,
  Shuffle,
  SkipBack,
  SkipForward,
  Volume2,
  VolumeX,
  X,
} from 'lucide-vue-next'
import { computed, nextTick, ref } from 'vue'
import AccountMenu from './components/AccountMenu.vue'
import FavoritesView from './components/FavoritesView.vue'
import LyricsPanel from './components/LyricsPanel.vue'
import { usePlayer } from './composables/usePlayer'
import { useSongTheme } from './composables/useSongTheme'
import { useDesktopLyrics } from './composables/useDesktopLyrics'
import { localAudioAccept } from './music/localLibrary'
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
  muted,
  volume,
  preview,
  resolving,
  error,
  select,
  step,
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
  account,
} = usePlayer()
const filePicker = ref<HTMLInputElement>()
async function importSelection(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  if (input.files) await importFiles(input.files)
  input.value = ''
}
const {
  visible: lyricsVisible,
  pending: lyricsPending,
  toggleWindow,
} = useDesktopLyrics(
  () => ({
    lines: track.value.lines,
    title: track.value.name,
    message: lyricMessage.value,
  }),
  audio,
  resolving,
  step,
  toggle,
  (message) => {
    error.value = message
  },
)
const windowLabel = computed(() => (lyricsVisible.value ? '关闭桌面歌词' : '显示桌面歌词'))
const modeLabel = computed(() => (shuffle.value ? '随机播放' : '列表循环'))
const theme = useSongTheme(track)
async function openLyrics() {
  navigate('player')
  await nextTick()
  document.getElementById('current-lyrics')?.scrollIntoView({ block: 'nearest' })
}
function stamp(seconds: number) {
  const whole = Math.floor(seconds)
  return Math.floor(whole / 60) + ':' + String(whole % 60).padStart(2, '0')
}
const progressLabel = computed(
  () => `${stamp(time.value).padStart(5, '0')} / ${stamp(duration.value).padStart(5, '0')}`,
)

const navButton =
  'flex min-h-10 w-full items-center gap-3 rounded-md px-3 text-left text-sm font-medium text-muted hover:bg-white/6 hover:text-white aria-[current=page]:bg-white/11 aria-[current=page]:font-semibold aria-[current=page]:text-white rail:justify-center rail:px-0 [&>svg]:size-[17px]'
const pillButton =
  'shrink-0 rounded-full bg-black/20 px-4 py-2 text-[13px] font-semibold text-ink hover:bg-black/30 disabled:cursor-wait disabled:opacity-70'
const iconButton =
  'grid size-10 shrink-0 place-items-center rounded-full text-muted hover:bg-white/8 hover:text-white aria-pressed:bg-white/12 aria-pressed:text-accent disabled:opacity-45 aria-pressed:[&>svg]:fill-current'
const trackButton = 'flex min-w-0 items-center gap-3 rounded-md p-1 text-left'
const byline = 'mt-0.5 block truncate text-xs text-muted'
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
          @logout="account(true)"
        />
        <button
          v-else
          :class="pillButton"
          class="ml-auto [--app-region:no-drag]"
          :disabled="status.pending || accountBusy"
          @click="account()"
        >
          {{
            status.restore === 'checking'
              ? '正在验证登录…'
              : status.restore === 'retry'
                ? '重试验证'
                : status.pending
                  ? '等待扫码确认…'
                  : '扫码登录'
          }}
        </button>
        <button
          v-if="status.restore === 'retry'"
          :disabled="accountBusy || status.pending"
          :class="pillButton"
          class="[--app-region:no-drag]"
          @click="account(true)"
        >
          退出账号
        </button>
      </header>
      <div role="status" class="shrink-0">
        <div
          v-if="status.reauthorize && !status.pending"
          class="flex items-center gap-3 px-8 py-1 text-sm text-ink compact:px-4"
        >
          <span class="wrap-anywhere">
            {{ status.message || '华为音乐连续拒绝请求。用原帐号重新扫码可保留播放队列。' }}
          </span>
          <button :class="pillButton" :disabled="accountBusy" @click="account(false, true)">
            重新扫码
          </button>
        </div>
        <p v-else-if="status.message" class="px-8 py-1 text-sm wrap-anywhere text-ink compact:px-4">
          {{ status.message }}
        </p>
      </div>
      <section
        v-if="showPlayer"
        class="mx-auto grid min-h-0 w-full max-w-[1120px] flex-1 grid-cols-[minmax(0,.97fr)_minmax(0,1fr)] content-center-safe items-center gap-[clamp(28px,5.2vw,78px)] overflow-auto px-[clamp(36px,8.8vw,128px)] pt-3 pb-8 compact:gap-7 compact:px-8 compact:pb-4 max-[590px]:grid-cols-1 max-[590px]:content-start max-[590px]:gap-6 max-[590px]:px-5"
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
            <button
              :class="iconButton"
              aria-label="收藏当前歌曲"
              :aria-pressed="isLiked(track)"
              :disabled="favoriteDisabled(track)"
              @click="favorite(track)"
            >
              <Heart class="size-[23px]" />
            </button>
          </div>
        </article>
        <LyricsPanel
          id="current-lyrics"
          :key="(track.online ? 'hw:' : '') + track.id"
          :lines="track.lines"
          :online="track.online"
          :active-line="activeLine"
          :lyric-message="lyricMessage"
          :preview="preview"
          :duration="duration"
          @seek="seek"
        />
      </section>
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
      <section
        v-else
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
            <button
              :class="pillButton"
              class="inline-flex items-center gap-2"
              :disabled="libraryBusy"
              @click="filePicker?.click()"
            >
              <ListPlus class="size-4" aria-hidden="true" />导入歌曲
            </button>
          </template>
        </div>
        <p v-if="!searching && libraryMessage" role="status" class="mb-3 wrap-anywhere">
          {{ libraryMessage }}
        </p>
        <div
          v-for="t in visibleTracks"
          :key="(t.online ? 'hw:' : '') + t.id"
          class="flex items-center gap-3.5 border-b border-white/9 py-2"
        >
          <button :class="trackButton" class="flex-1" @click="select(t, visibleTracks)">
            <Disc3 class="size-5 shrink-0 text-muted" /><span class="min-w-0">
              <strong class="block truncate">{{ t.name }}</strong>
              <small :class="byline"
                >{{ t.artist }}<template v-if="t.album"> · {{ t.album }}</template></small
              >
            </span>
          </button>
          <span class="text-xs text-muted tabular-nums">{{
            t.duration ? stamp(t.duration) : ''
          }}</span>
          <button
            :class="iconButton"
            :aria-label="'收藏' + t.name"
            :aria-pressed="isLiked(t)"
            :disabled="favoriteDisabled(t)"
            @click="favorite(t)"
          >
            <Heart class="w-5" />
          </button>
        </div>
        <p v-if="searching && loading" role="status">正在搜索华为音乐…</p>
        <p v-else-if="searching && searchError" role="alert">
          {{ searchError }}
          <button class="ml-2 text-ink underline underline-offset-4" @click="loadMore">重试</button>
        </p>
        <button v-else-if="searching && more" :class="pillButton" class="mt-4" @click="loadMore">
          更多结果
        </button>
        <p v-else-if="!visibleTracks.length">
          {{ searching ? '没有找到匹配的歌曲。' : '点歌曲旁的爱心，就能在这里找到它。' }}
        </p>
      </section>
    </main>
    <footer
      class="relative col-span-full grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center bg-inherit px-6 compact:px-4 max-[590px]:px-2"
    >
      <div class="group absolute inset-x-0 -top-3 z-10 flex h-6 items-center">
        <progress
          aria-hidden="true"
          class="pointer-events-none h-0.5 w-full appearance-none group-hover:h-1.5 group-active:h-1.5 group-has-focus-visible:h-1.5 motion-safe:transition-[height] [&::-webkit-progress-bar]:bg-white/20 [&::-webkit-progress-value]:bg-ink"
          :max="duration || 1"
          :value="time"
        ></progress>
        <input
          class="absolute inset-0 size-full cursor-pointer appearance-none bg-transparent focus-visible:outline-offset-0! [&::-webkit-slider-thumb]:size-3.5 [&::-webkit-slider-thumb]:scale-50 [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-white [&::-webkit-slider-thumb]:opacity-0 motion-safe:[&::-webkit-slider-thumb]:transition-[scale,opacity] [&:is(:hover,:active,:focus-visible)::-webkit-slider-thumb]:scale-100 [&:is(:hover,:active,:focus-visible)::-webkit-slider-thumb]:opacity-100"
          type="range"
          aria-label="播放进度"
          :aria-valuetext="progressLabel"
          min="0"
          :max="duration"
          step=".05"
          :value="time"
          @input="seek(Number(($event.target as HTMLInputElement).value))"
        />
        <span
          aria-hidden="true"
          :data-progress="`${duration > 0 ? (time / duration) * 100 : 0}%`"
          class="pointer-events-none absolute bottom-full left-[clamp(3.5rem,attr(data-progress_type(<percentage>),0%),100%_-_3.5rem)] -translate-x-1/2 rounded bg-neutral-800 px-3 py-1.5 text-xs font-medium whitespace-nowrap text-white tabular-nums opacity-0 group-hover:opacity-100 group-active:opacity-100 group-has-focus-visible:opacity-100 motion-safe:transition-opacity"
        >
          {{ progressLabel }}
        </span>
      </div>
      <button
        :class="trackButton"
        class="group max-w-full justify-self-start"
        :aria-label="'正在播放：' + track.name + '，查看歌词'"
        title="查看歌词"
        @click="openLyrics"
      >
        <span class="relative grid size-10 shrink-0 place-items-center overflow-hidden rounded">
          <img
            v-if="track.cover"
            class="size-full object-cover"
            :src="track.cover"
            referrerpolicy="no-referrer"
            alt=""
          />
          <Disc3 v-else class="size-7" />
          <span
            aria-hidden="true"
            class="pointer-events-none absolute inset-0 grid place-items-center bg-black/50 text-white opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100 motion-safe:transition-opacity"
          >
            <MoveDiagonal class="size-5" />
          </span>
        </span>
        <span class="min-w-0 max-[470px]:sr-only">
          <strong class="block truncate text-sm">{{ track.name }}</strong>
          <small :class="byline">{{ track.artist }}</small>
        </span>
      </button>
      <div class="flex items-center gap-3 compact:gap-1">
        <button :class="iconButton" aria-label="上一首" @click="step(-1)">
          <SkipBack class="w-[17px] fill-current" />
        </button>
        <button
          class="grid h-11 w-20 place-items-center rounded-full bg-white/12 text-ink hover:bg-white/20 disabled:opacity-70 compact:h-10 compact:w-16 [&>svg]:size-5 [&>svg]:fill-current"
          :disabled="resolving"
          :aria-label="playing ? '暂停' : '播放'"
          @click="toggle"
        >
          <Pause v-if="playing" /><Play v-else />
        </button>
        <button :class="iconButton" aria-label="下一首" @click="step(1)">
          <SkipForward class="w-[17px] fill-current" />
        </button>
      </div>
      <div
        class="flex items-center justify-self-end gap-2"
        @keydown.m.exact.prevent="!$event.repeat && (muted = !muted)"
      >
        <span class="text-xs text-muted tabular-nums max-[540px]:hidden">
          {{ stamp(time) }} / {{ stamp(duration) }}
        </span>
        <button
          :class="iconButton"
          class="font-semibold"
          :title="windowLabel"
          :aria-label="windowLabel"
          :aria-pressed="lyricsVisible"
          :disabled="lyricsPending"
          @click="toggleWindow"
        >
          词
        </button>
        <button
          :class="iconButton"
          :title="modeLabel"
          :aria-label="modeLabel + '，切换播放模式'"
          @click="toggleMode"
        >
          <Shuffle v-if="shuffle" class="size-[18px]" /><Repeat2 v-else class="size-[18px]" />
        </button>
        <button
          :class="iconButton"
          class="[interest-delay-start:0s]"
          aria-label="音量设置"
          aria-keyshortcuts="M"
          :title="muted ? '音量设置（右键取消静音）' : '音量设置（右键静音）'"
          interestfor="volume-panel"
          popovertarget="volume-panel"
          popovertargetaction="show"
          @contextmenu.prevent="muted = !muted"
        >
          <VolumeX v-if="muted" class="w-5" /><Volume2 v-else class="w-5" />
        </button>
        <div
          id="volume-panel"
          popover="auto"
          class="fixed inset-auto right-[anchor(right)] bottom-[calc(anchor(top)+3px)] m-0 w-10 rounded-xl bg-neutral-700/90 py-4 [position-anchor:auto]"
        >
          <span
            aria-hidden="true"
            class="block text-center text-xs/4 font-medium text-white tabular-nums select-none"
          >
            {{ volume }}%
          </span>
          <div class="relative mt-1.5 h-37">
            <progress
              aria-hidden="true"
              :value="volume"
              max="100"
              class="pointer-events-none absolute top-1.5 left-1/2 h-34 w-1 -translate-x-1/2 appearance-none overflow-hidden rounded-full [direction:rtl] [writing-mode:vertical-lr] [&::-webkit-progress-bar]:bg-black/35 [&::-webkit-progress-value]:bg-accent"
            ></progress>
            <input
              id="volume-slider"
              v-model.number="volume"
              type="range"
              min="0"
              max="100"
              aria-label="音量"
              aria-orientation="vertical"
              aria-keyshortcuts="M"
              :aria-valuetext="`${volume}%`"
              class="absolute inset-0 h-full w-full cursor-pointer appearance-none rounded-lg bg-transparent [direction:rtl] [writing-mode:vertical-lr] focus-visible:outline-offset-0! [&::-webkit-slider-thumb]:size-3 [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-white"
            />
          </div>
        </div>
      </div>
    </footer>
    <p
      v-if="error"
      role="alert"
      class="absolute right-5 bottom-[94px] flex max-w-[min(540px,86vw)] items-center gap-3 rounded-md bg-[#663a37] px-4 py-2.5 text-sm text-white compact:bottom-[76px]"
    >
      {{ error }}
      <button
        class="grid size-7 shrink-0 place-items-center rounded hover:bg-white/10"
        aria-label="关闭提示"
        @click="error = ''"
      >
        <X :size="16" />
      </button>
    </p>
    <audio
      ref="audio"
      :src="src"
      :volume="volume / 100"
      :muted="muted"
      preload="auto"
      @play="playing = true"
      @pause="playing = false"
      @timeupdate="time = audio?.currentTime || 0"
      @loadedmetadata="
        duration = Number.isFinite(audio?.duration) ? audio!.duration : track.duration
      "
      @ended="!resolving && step(1)"
      @error="error = '音频加载失败，请点播放重新获取资源。'"
    />
  </div>
</template>
