import assert from 'node:assert/strict'
import test from 'node:test'
import { observePlayback } from '../src/music/playbackTrace.ts'

test('播放一段时间后中断，并与同一首歌重播时的首次加载错误区分', () => {
  const audio = Object.assign(new EventTarget(), {
    currentTime: 0,
    duration: NaN,
    readyState: 0,
    networkState: 2,
    src: 'https://cdn.example/private',
  })
  const events = []
  const report = (params) => events.push(Object.fromEntries(params))
  const song = { id: '42', attempt: 1, cached: false, preview: false }
  const first = observePlayback(audio, song, report)
  audio.duration = 240
  audio.dispatchEvent(new Event('playing'))
  audio.currentTime = 91.25
  audio.dispatchEvent(new Event('waiting'))
  audio.error = { code: 2, message: 'private' }
  audio.dispatchEvent(new Event('error'))
  first.stop()
  audio.currentTime = 0
  audio.duration = NaN
  const next = observePlayback(audio, { ...song, attempt: 2, cached: true }, report)
  audio.error = { code: 3 }
  audio.dispatchEvent(new Event('error'))
  next.stop()
  audio.dispatchEvent(new Event('playing'))
  assert.deepEqual(
    events.map((e) => [e.attempt, e.event, e.played, e.positionMs, e.durationMs, e.code, e.cached]),
    [
      ['1', 'playing', '1', '0', '240000', '0', undefined],
      ['1', 'waiting', '1', '91250', '240000', '0', undefined],
      ['1', 'error', '1', '91250', '240000', '2', undefined],
      ['2', 'error', undefined, '0', '0', '3', '1'],
    ],
  )
  assert.doesNotMatch(JSON.stringify(events), /private/)
})
