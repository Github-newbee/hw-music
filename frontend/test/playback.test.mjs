import assert from 'node:assert/strict'
import test from 'node:test'
import { shuffleStep } from '../src/music/shuffle.ts'
import { lyricPair, mediaTimeAt } from '../src/music/desktopLyrics.ts'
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
  const pair = (index, time) => lyricPair(lines, index, time, 10, '地出', '')
  assert.deepEqual(pair(-1, 0), { current: '地出', next: '山海', progress: 100 })
  assert.deepEqual(pair(0, 3), { current: '山海', next: '归途', progress: 25 })
  assert.deepEqual(pair(1, 12), { current: '归途', next: '', progress: 100 })
  assert.deepEqual(
    lyricPair(
      [
        [null, '甲'],
        [null, '乙'],
      ],
      -1,
      0,
      0,
      '',
      '',
    ),
    {
      current: '甲',
      next: '乙',
      progress: 100,
    },
  )
  assert.equal(lyricPair([], -1, 0, 0, '地出', '正在加载歌词…').next, '正在加载歌词…')
})

test('桌面歌词在音频采样之间跨行，暂停、跳转和结束时按音频位置校准', () => {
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
