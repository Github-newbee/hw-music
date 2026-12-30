import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { setImmediate } from 'node:timers/promises'
import { createServer } from 'vite'
import { createRenderer } from 'vue'

let usePlayer
before(async () => {
  globalThis.window = { setTimeout: (...args) => setTimeout(...args) }
  const server = await createServer({
    root: fileURLToPath(new URL('../', import.meta.url)),
    configFile: false,
    server: { middlewareMode: true, watch: null, hmr: false },
    optimizeDeps: { noDiscovery: true },
  })
  try {
    ;({ usePlayer } = await server.ssrLoadModule('/src/composables/usePlayer.ts'))
  } finally {
    await server.close()
  }
})
after(() => {
  delete globalThis.window
})

const guest = { loggedIn: false, sessionVersion: 0, pending: false }
const signedIn = { ...guest, loggedIn: true, sessionVersion: 1 }
const expired = { ...guest, sessionVersion: 1, message: '请重新扫码' }
const cloud = { id: 'cloud', name: '帐号收藏', online: true, lines: [], duration: 60 }
const unauthorized = () =>
  Response.json({ error: expired.message, status: expired }, { status: 401 })

async function mountPlayer(t, request) {
  t.mock.method(globalThis, 'fetch', async (url, { method, signal }) => {
    const { pathname: path, searchParams } = new URL(url, 'http://localhost')
    if (path === '/api/favorites' && method === 'GET')
      return Response.json({ songs: [cloud], more: false })
    return request(path, searchParams, signal)
  })
  let player
  const renderer = createRenderer({ createComment: () => ({}), insert() {}, remove() {} })
  const app = renderer.createApp({
    setup() {
      player = usePlayer()
      return () => null
    },
  })
  app.mount({})
  t.after(() => app.unmount())
  await setImmediate()
  return player
}

test('重复登录只提交一次，响应丢失后重新查询并轮询到授权完成', async (t) => {
  const login = Promise.withResolvers()
  let attempts = 0
  let poll
  t.mock.method(window, 'setTimeout', (fn) => {
    poll = fn
  })
  const states = [guest, { ...guest, pending: true }, signedIn]
  const player = await mountPlayer(t, (path) => {
    if (path === '/api/login') {
      attempts++
      return login.promise
    }
    return Response.json(states.shift())
  })
  const pending = player.account()
  assert.ok(player.accountBusy.value)
  await player.account()
  login.reject(new Error('响应丢失'))
  await pending
  assert.equal(attempts, 1)
  assert.ok(player.status.value.pending)
  await poll()
  assert.ok(player.status.value.loggedIn)
  assert.equal(player.accountBusy.value, false)
})

test('关闭会话通知不影响重新扫码，同一状态轮询不重弹，退出后显示新提示', async (t) => {
  let poll
  t.mock.method(window, 'setTimeout', (fn) => {
    poll = fn
  })
  let status = { ...signedIn, reauthorize: true, message: '' }
  const player = await mountPlayer(t, (path, params) => {
    if (path === '/api/login' && params.has('reauthorize'))
      status = { ...status, pending: true, message: '请在华为授权页完成扫码。' }
    if (path === '/api/logout')
      status = { ...guest, sessionVersion: 1, message: '已退出本次会话。' }
    return Response.json(status)
  })
  assert.match(player.accountNotice.value, /重新扫码/)
  player.accountNotice.value = ''
  assert.ok(player.canReauthorize.value)
  await player.account(false, true)
  assert.equal(player.accountNotice.value, '请在华为授权页完成扫码。')
  player.accountNotice.value = ''
  await poll()
  assert.equal(player.accountNotice.value, '')
  status = { ...signedIn, message: '' }
  await poll()
  await player.account(true)
  assert.equal(player.accountNotice.value, '已退出本次会话。')
  player.accountNotice.value = ''
  assert.equal(player.status.value.loggedIn, false)
  assert.equal(player.status.value.message, '已退出本次会话。')
})

test('混合队列播放本地歌曲时退出，换帐号后切歌不再访问旧云端歌曲', async (t) => {
  let status = signedIn
  let plays = 0
  const player = await mountPlayer(t, (path) => {
    if (path === '/api/logout') status = { ...guest, sessionVersion: 1 }
    if (path === '/api/login') status = { ...signedIn, sessionVersion: 2 }
    if (path === '/api/play') plays++
    return Response.json(status)
  })
  player.navigate('library')
  const [first, second] = player.visibleTracks.value
  await player.select(first, [first, cloud, second])
  player.time.value = 12
  await player.account(true)
  assert.equal(player.time.value, 12)
  assert.equal(player.track.value.id, first.id)
  await player.account(false)
  player.step(1)
  await setImmediate()
  assert.equal(plays, 0)
  assert.equal(player.track.value.id, second.id)
})

test('播放和收藏连续被拒时保留登录、云端收藏和混合队列', async (t) => {
  let plays = 0
  const player = await mountPlayer(t, (path) => {
    if (path === '/api/status') return Response.json(signedIn)
    if (path === '/api/play') plays++
    return Response.json({ error: '华为音乐未允许本次请求（业务码 990000）。' }, { status: 400 })
  })
  player.navigate('library')
  const [first, second] = player.visibleTracks.value
  await player.select(first, [first, cloud, second])
  player.time.value = 12
  player.step(1)
  await setImmediate()
  assert.match(player.error.value, /990000/)
  await player.favorite(cloud)
  assert.match(player.error.value, /取消收藏失败.*990000/)
  assert.ok(player.status.value.loggedIn)
  assert.ok(player.isLiked(cloud))
  assert.equal(player.track.value.id, first.id)
  assert.equal(player.time.value, 12)
  player.step(1)
  await setImmediate()
  assert.equal(plays, 2)
})

test('跨接口拒绝后重新扫码，取消和同帐号成功均保留当前歌曲、进度和队列', async (t) => {
  let notify
  window.mygo = {
    on(event, listener) {
      if (event === 'session-reauthorize') notify = listener
    },
  }
  t.after(() => {
    delete window.mygo
  })
  let status = signedIn
  const calls = []
  const player = await mountPlayer(t, (path, params) => {
    if (path === '/api/login') {
      calls.push(params.get('reauthorize'))
      return Response.json({ ...status, pending: true })
    }
    calls.push(path)
    if (path === '/api/play') return Response.json({ url: 'https://example.org/music', lyrics: {} })
    return Response.json(status)
  })
  player.navigate('library')
  const [local] = player.visibleTracks.value
  await player.select(cloud, [cloud, local])
  player.time.value = 23
  status = { ...signedIn, reauthorize: true }
  notify(0)
  await setImmediate()
  assert.ok(!player.status.value.reauthorize)
  notify(1)
  await setImmediate()
  assert.ok(player.status.value.reauthorize)
  await player.account(false, true)
  assert.ok(player.status.value.reauthorize)
  status = signedIn
  await player.account(false, true)
  assert.ok(!player.status.value.reauthorize)
  assert.equal(calls.filter((value) => value === '1').length, 2)
  assert.ok(!calls.includes('/api/logout'))
  assert.equal(player.track.value.id, cloud.id)
  assert.equal(player.time.value, 23)
  assert.ok(player.isLiked(cloud))
  player.step(1)
  await setImmediate()
  assert.equal(player.track.value.id, local.id)
})

test('网络错误保留帐号，收藏确认失效后清空爱心并回到游客状态', async (t) => {
  let offline = true
  const player = await mountPlayer(t, (path) => {
    if (path === '/api/status') return Response.json(signedIn)
    if (offline) throw new Error('断网')
    return unauthorized()
  })
  assert.ok(player.isLiked(cloud))
  await player.favorite(cloud)
  assert.ok(player.status.value.loggedIn)
  assert.ok(player.isLiked(cloud))
  offline = false
  await player.favorite(cloud)
  assert.equal(player.status.value.loggedIn, false)
  assert.equal(player.status.value.message, expired.message)
  assert.equal(player.isLiked(cloud), false)
})

test('后台检查只同步当前会话的失效通知，不中断本地歌曲', async (t) => {
  let notify
  window.mygo = {
    on(event, listener) {
      if (event === 'session-expired') notify = listener
      return () => {
        notify = undefined
      }
    },
  }
  t.after(() => {
    delete window.mygo
  })
  let status = signedIn
  const player = await mountPlayer(t, () => Response.json(status))
  player.navigate('library')
  const [local] = player.visibleTracks.value
  await player.select(local, [local, cloud])
  player.time.value = 15
  status = expired
  notify(0)
  await setImmediate()
  assert.ok(player.status.value.loggedIn)
  assert.ok(player.isLiked(cloud))
  notify(1)
  await setImmediate()
  assert.equal(player.status.value.loggedIn, false)
  assert.equal(player.status.value.message, expired.message)
  assert.equal(player.isLiked(cloud), false)
  assert.equal(player.track.value.id, local.id)
  assert.equal(player.time.value, 15)
})

test('旧播放请求的失效响应不能登出新帐号', async (t) => {
  const late = Promise.withResolvers()
  let status = signedIn
  let signal
  const player = await mountPlayer(t, (path, _, abortSignal) => {
    if (path === '/api/play') {
      signal = abortSignal
      return late.promise
    }
    if (path === '/api/logout') status = { ...guest, sessionVersion: 1 }
    if (path === '/api/login') status = { ...signedIn, sessionVersion: 2 }
    return Response.json(status)
  })
  const playing = player.select(cloud)
  await player.account(true)
  assert.ok(signal.aborted)
  await player.account(false)
  late.resolve(unauthorized())
  await playing
  assert.equal(player.status.value.sessionVersion, 2)
  assert.ok(player.status.value.loggedIn)
  assert.equal(player.error.value, '')
})

test('切歌取消上一请求，同一帐号的过期响应不影响新选择', async (t) => {
  const late = Promise.withResolvers()
  const latest = Promise.withResolvers()
  const second = { ...cloud, id: 'second' }
  let signal
  const player = await mountPlayer(t, (path, params, abortSignal) => {
    if (path !== '/api/play') return Response.json(signedIn)
    if (params.get('id') === second.id) return latest.promise
    signal = abortSignal
    return late.promise
  })
  const firstPlay = player.select(cloud)
  const secondPlay = player.select(second)
  assert.ok(signal.aborted)
  late.resolve(unauthorized())
  await firstPlay
  assert.ok(player.status.value.loggedIn)
  assert.ok(player.resolving.value)
  latest.resolve(Response.json({ url: 'https://example.org/music', lyrics: {} }))
  await secondPlay
  assert.equal(player.track.value.id, second.id)
  assert.equal(player.error.value, '')
})

test('本地音频延迟拒绝播放不会覆盖新歌曲的状态', async (t) => {
  const player = await mountPlayer(t, () => Response.json(guest))
  const [first, second] = player.visibleTracks.value
  const late = Promise.withResolvers()
  let calls = 0
  player.audio.value = Object.assign(new EventTarget(), {
    currentTime: 0,
    paused: true,
    load() {},
    pause() {},
    play: () => (++calls === 1 ? late.promise : Promise.resolve()),
  })
  const pending = player.select(first)
  await setImmediate()
  await player.select(second)
  late.reject(new Error('先前的播放失败'))
  await pending
  assert.equal(player.track.value.id, second.id)
  assert.equal(player.error.value, '')
})

test('搜索防抖、翻页去重，改词后取消旧请求并丢弃迟到的结果', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const late = Promise.withResolvers()
  const calls = []
  let signal
  const player = await mountPlayer(t, (path, params, abortSignal) => {
    if (path !== '/api/search') return Response.json(guest)
    const query = params.get('q')
    const start = Number(params.get('start'))
    calls.push([query, start])
    if (query === '旧') {
      signal = abortSignal
      return late.promise
    }
    if (!start) return Response.json({ songs: [cloud, cloud], next: 20, more: true })
    return Response.json({ songs: [cloud, { ...cloud, id: 'next' }], next: 40, more: false })
  })
  player.query.value = '旧'
  t.mock.timers.tick(350)
  player.query.value = '新'
  assert.ok(signal.aborted)
  t.mock.timers.tick(200)
  player.query.value = ' 新歌 '
  late.resolve(Response.json({ songs: [{ ...cloud, id: 'old' }], more: false }))
  await setImmediate()
  assert.ok(player.loading.value)
  assert.deepEqual(player.visibleTracks.value, [])
  t.mock.timers.tick(350)
  await setImmediate()
  assert.ok(player.more.value)
  player.loadMore()
  player.loadMore()
  await setImmediate()
  assert.deepEqual(calls, [
    ['旧', 0],
    ['新歌', 0],
    ['新歌', 20],
  ])
  assert.deepEqual(
    player.visibleTracks.value.map((song) => song.id),
    [cloud.id, 'next'],
  )
  assert.equal(player.more.value, false)
})

test('卸载同时取消搜索和播放，迟到的失败不再显示', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const late = Promise.withResolvers()
  const signals = new Map()
  const player = await mountPlayer(t, (path, _, signal) => {
    if (path === '/api/status') return Response.json(guest)
    signals.set(path, signal)
    return late.promise
  })
  player.query.value = '歌'
  t.mock.timers.tick(350)
  const pending = player.select(cloud)
  t.after(async () => {
    assert.ok(signals.get('/api/search').aborted)
    assert.ok(signals.get('/api/play').aborted)
    late.reject(new Error('卸载后失败'))
    await pending
    assert.equal(player.error.value, '')
    assert.equal(player.searchError.value, '')
  })
})
