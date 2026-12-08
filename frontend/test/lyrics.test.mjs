import assert from 'node:assert/strict'
import test from 'node:test'
import { parseLyrics } from '../src/music/lyrics.ts'

test('原句和注音分行显示并共用时间戳', () => {
  assert.deepEqual(parseLyrics('[00:01][00:05]山海^saan hoi'), [
    [1, '山海\nsaan hoi'],
    [5, '山海\nsaan hoi'],
  ])
  assert.deepEqual(parseLyrics('[1200,800]<0,400>山<400,400>海 ^ <0,400>saan hoi'), [
    [1.2, '山海\nsaan hoi'],
  ])
  assert.deepEqual(parseLyrics(' ^ 山海 ^^ saan hoi ^ 山与海 ^\n下一句'), [
    [null, '山海\nsaan hoi\n山与海'],
    [null, '下一句'],
  ])
})
