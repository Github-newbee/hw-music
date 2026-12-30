import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope, nextTick, ref, shallowRef } from 'vue'
import { usePlaybackClock } from '../src/composables/music/usePlaybackClock.ts'
import { shuffleStep } from '../src/music/shuffle.ts'
import { lyricPair, lyricProgress, mediaTimeAt } from '../src/music/desktopLyrics.ts'
import { activeLineAt } from '../src/music/lyrics.ts'

test('随机播放每轮遍历队列，跨轮不连播同一首，上一首可回到原曲', () => {
  for (const length of [1, 2, 7]) {
    let current = length - 1
    let position
    const visited = [current]
    function step(direction) {
      position = shuffleStep(length, current, direction, position)
      current = position.order[position.cursor]
      return current
    }
    for (let i = 1; i < length * 4; i++) {
      const previous = current
      visited.push(step(1))
      if (length > 1) assert.notEqual(current, previous)
      assert.equal(step(-1), previous)
      assert.equal(step(1), visited[i])
    }
    for (let i = 0; i < visited.length; i += length)
      assert.equal(new Set(visited.slice(i, i + length)).size, length)
    for (let i = 0; i < length * 3; i++) {
      const previous = current
      const back = step(-1)
      if (length > 1) assert.notEqual(back, previous)
      assert.equal(step(1), previous)
      assert.equal(step(-1), back)
    }
  }
})

test('桌面歌词按主播放器的时间显示两句原文，处理前奏、末句及纯文本', () => {
  const lines = [
    [2, '山海\nsaan hoi'],
    [6, '归途'],
  ]
  const pair = (index, time, lyrics = lines) => {
    const pair = lyricPair(lyrics, index, 10, '地出', '')
    const progress = lyricProgress({ pair, time, sampledAt: 0, duration: 10, rate: 0 }, 0)
    return { current: pair.current, next: pair.next, progress }
  }
  assert.deepEqual(pair(-1, 0), { current: '地出', next: '山海', progress: 100 })
  assert.deepEqual(pair(0, 3), { current: '山海', next: '归途', progress: 25 })
  assert.deepEqual(pair(1, 12), { current: '归途', next: '', progress: 100 })
  assert.deepEqual(
    pair(-1, 0, [
      [null, '甲'],
      [null, '乙'],
    ]),
    {
      current: '甲',
      next: '乙',
      progress: 100,
    },
  )
  assert.equal(lyricPair([], -1, 0, '地出', '正在加载歌词…').next, '正在加载歌词…')
})

test('音频位置决定当前行，行内进度处理暂停、跳转、倍速和结束', () => {
  const clock = { time: 3.9, sampledAt: 1000, rate: 1, duration: 8 }
  const lines = [
    [2, '甲'],
    [4, '乙'],
    [4, '丙'],
  ]
  assert.equal(activeLineAt(lines, 0), -1)
  assert.equal(activeLineAt(lines, mediaTimeAt(clock, 1000)), 0)
  assert.equal(activeLineAt(lines, mediaTimeAt(clock, 1100)), 2)
  assert.equal(mediaTimeAt({ ...clock, rate: 0 }, 2000), 3.9)
  assert.equal(mediaTimeAt({ ...clock, time: 1, sampledAt: 2000 }, 2100), 1.1)
  assert.equal(mediaTimeAt({ ...clock, rate: 2 }, 2000), 5.9)
  assert.equal(mediaTimeAt(clock, 8000), 8)
  assert.equal(activeLineAt([[null, '甲']], 5), -1)
})

test('桌面歌词收到下一次采样前只推进本行，窗口时钟偏差不能改变当前行', () => {
  const lines = [
    [0, '甲'],
    [10, '乙'],
    [14, '丙'],
    [16, '丁'],
    [20, '戊'],
  ]
  const time = 12
  const pair = lyricPair(lines, activeLineAt(lines, time), 30, '', '')
  const clock = { pair, time, sampledAt: 100, duration: 30, rate: 1 }
  assert.deepEqual(pair, { current: '乙', next: '丙', start: 10, end: 14 })
  assert.equal(lyricProgress(clock, 0), 50)
  assert.equal(lyricProgress(clock, 1100), 75)
  assert.equal(lyricProgress(clock, 12100), 100)
  assert.equal(lyricProgress({ ...clock, rate: 0 }, 12100), 50)
})

test('换行时复核实际音频位置，缓冲、跳转、切歌和卸载取消旧定时器', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const scope = effectScope()
  t.after(() => scope.stop())
  const media = Object.assign(new EventTarget(), {
    currentTime: 3.75,
    paused: false,
    playbackRate: 1,
    readyState: 4,
    HAVE_FUTURE_DATA: 3,
  })
  const time = ref(0)
  const lines = ref([
    [0, '甲'],
    [4, '乙'],
    [6, '丙'],
  ])
  const active = () => activeLineAt(lines.value, time.value)
  const { playing, rate } = scope.run(() =>
    usePlaybackClock(shallowRef(media), time, () => lines.value[active() + 1]?.[0]),
  )
  const event = async (name, change) => {
    Object.assign(media, change)
    media.dispatchEvent(new Event(name))
    await nextTick()
  }
  assert.equal(playing.value, true)
  media.currentTime = 3.99
  t.mock.timers.tick(250)
  await nextTick()
  assert.equal(active(), 0)
  media.currentTime = 4.01
  t.mock.timers.tick(16)
  await nextTick()
  assert.equal(active(), 1)
  await event('waiting', { readyState: 2 })
  assert.equal(rate.value, 0)
  media.currentTime = 6.1
  t.mock.timers.tick(3000)
  assert.equal(active(), 1)
  await event('playing', { readyState: 4 })
  assert.equal(active(), 2)
  await event('seeking', { currentTime: 3.5, seeking: true })
  assert.equal(rate.value, 0)
  assert.equal(active(), 0)
  await event('seeked', { seeking: false, playbackRate: 2 })
  media.currentTime = 4
  t.mock.timers.tick(250)
  await nextTick()
  assert.equal(active(), 1)
  lines.value = [
    [0, '新曲'],
    [12, '尾声'],
  ]
  await nextTick()
  media.currentTime = 7
  t.mock.timers.tick(1000)
  assert.equal(time.value, 4)
  await event('pause', { paused: true })
  assert.equal(time.value, 7)
  assert.equal(playing.value, false)
  assert.equal(rate.value, 0)
  await event('play', { paused: false })
  scope.stop()
  await event('timeupdate', { currentTime: 13 })
  t.mock.timers.tick(5000)
  assert.equal(time.value, 7)
})
