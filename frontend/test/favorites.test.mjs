import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope, ref } from 'vue'
import { useFavorites } from '../src/composables/useFavorites.ts'

const song = (id, online = true) => ({ id, online, name: id, lines: [], duration: 42 })
const page = (...ids) => ({ songs: ids.map((id) => song(id)), next: ids.length, more: false })

function setup(t, api, saved = [song('legacy')]) {
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  const storage = new Map([
    ['hw-music.favorites', '["hw:legacy","demo"]'],
    ['hw-music.saved-online', JSON.stringify(saved)],
  ])
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: { getItem: (key) => storage.get(key), setItem: (key, value) => storage.set(key, value) },
  })
  const status = ref({ loggedIn: false, sessionVersion: 0 })
  const error = ref('')
  const scope = effectScope()
  const favorites = scope.run(() => useFavorites(api, status, error, () => false))
  t.after(() => {
    scope.stop()
    if (previous) Object.defineProperty(globalThis, 'localStorage', previous)
    else delete globalThis.localStorage
  })
  return {
    ...favorites,
    error,
    storage,
    ids: () => favorites.online.value.map((s) => s.id),
    async login(version) {
      status.value = { loggedIn: !!version, sessionVersion: version }
      await Promise.resolve()
    },
  }
}

test('损坏的游客记录不妨碍读取旧收藏和保存新歌曲', async (t) => {
  const f = setup(t, {}, [
    null,
    7,
    {},
    { id: 'legacy', name: '原曲', duration: 'Unknown' },
    { id: 'legacy', name: null },
  ])
  assert.deepEqual(f.ids(), ['legacy'])
  assert.equal(f.online.value[0].name, '原曲')
  assert.equal(f.online.value[0].duration, 0)
  await f.favorite(song('new'))
  assert.deepEqual(
    JSON.parse(f.storage.get('hw-music.saved-online')).map((s) => s.id),
    ['legacy', 'new'],
  )
  assert.ok(f.isLiked(song('demo', false)))
})

test('游客和本机歌曲独立保存；登录读云端、增删、重登及手机修改不合并旧副本', async (t) => {
  const cloud = new Set(['legacy', 'phone'])
  const writes = []
  const f = setup(t, {
    favorites: async () => page(...cloud),
    async setFavorite(id, liked, version) {
      writes.push([id, liked, version])
      if (liked) cloud.add(id)
      else cloud.delete(id)
    },
  })
  assert.deepEqual(f.ids(), ['legacy'])
  await f.favorite(song('guest'))
  await f.favorite(song('legacy'))
  assert.deepEqual(f.ids(), ['guest'])
  await f.login(1)
  assert.deepEqual(f.ids(), ['legacy', 'phone'])
  await f.favorite(song('file:local', false))
  await f.favorite(song('legacy'))
  await f.favorite(song('desktop'))
  assert.deepEqual(writes, [
    ['legacy', false, 1],
    ['desktop', true, 1],
  ])
  assert.deepEqual([...cloud], ['phone', 'desktop'])
  await f.login(0)
  assert.deepEqual(f.ids(), ['guest'])
  assert.deepEqual(JSON.parse(f.storage.get('hw-music.favorites')), [
    'demo',
    'hw:guest',
    'file:local',
  ])
  await f.login(2)
  assert.deepEqual(f.ids(), ['phone', 'desktop'])
  cloud.clear()
  await f.refreshFavorites()
  assert.deepEqual(f.ids(), [])
  assert.ok(f.isLiked(song('file:local', false)))
})

test('同一首只写一次，云端拒绝时保留爱心和列表，失败后可重试', async (t) => {
  const write = Promise.withResolvers()
  let calls = 0
  const f = setup(t, {
    favorites: async () => page('a'),
    setFavorite: () => (++calls === 1 ? write.promise : Promise.resolve()),
  })
  await f.login(1)
  const pending = f.favorite(song('a'))
  await f.favorite(song('a'))
  assert.equal(calls, 1)
  assert.ok(f.favoriteDisabled(song('a')))
  write.reject(new Error('拒绝'))
  await pending
  assert.deepEqual(f.ids(), ['a'])
  assert.match(f.error.value, /取消收藏失败.*拒绝/)
  await f.favorite(song('a'))
  assert.deepEqual(f.ids(), [])
  assert.equal(f.error.value, '')
})

test('分页中断不替换已有收藏；切换帐号后丢弃旧分页和旧写入', async (t) => {
  const latePage = Promise.withResolvers()
  const lateWrite = Promise.withResolvers()
  let fail = false
  const f = setup(t, {
    async favorites(start, version) {
      if (version === 1) return latePage.promise
      if (version === 3) return page('new')
      if (start === 0) return { ...page('one'), more: true, next: 50 }
      assert.equal(start, 50)
      if (fail) throw new Error('断网')
      return page('two')
    },
    setFavorite: () => lateWrite.promise,
  })
  await f.login(1)
  assert.ok(f.favoriteDisabled(song('one')))
  await f.login(2)
  latePage.resolve(page('old'))
  await Promise.resolve()
  assert.deepEqual(f.ids(), ['one', 'two'])
  fail = true
  await f.refreshFavorites()
  assert.match(f.error.value, /断网/)
  assert.deepEqual(f.ids(), ['one', 'two'])
  const pending = f.favorite(song('new'))
  await f.login(3)
  lateWrite.reject(new Error('旧帐号失败'))
  await pending
  assert.deepEqual(f.ids(), ['new'])
  assert.equal(f.error.value, '')
})
