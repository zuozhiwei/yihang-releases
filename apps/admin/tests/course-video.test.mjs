import assert from 'node:assert/strict'
import { registerHooks } from 'node:module'
import test from 'node:test'

// Node strips types but needs explicit extensions for the renderer's imports.
const hook = registerHooks({
  resolve(id, context, next) {
    return next(['./coursePlatform', './legacyCourseSteps'].includes(id) ? id + '.ts' : id, context)
  },
})
const { normalizeCourseVideo } = await import('../../../packages/contracts/markdown.ts')
hook.deregister()

const id = 'BV1ab2cd3ef4'
const page = 'https://www.bilibili.com/video/' + id
const player = '//player.bilibili.com/player.html?bvid=' + id

test('BV codes and desktop or mobile Bilibili links produce the same clean HTTPS page', () => {
  assert.equal(normalizeCourseVideo('  ' + id + '\n'), page)
  for (const host of ['www.bilibili.com', 'bilibili.com', 'm.bilibili.com']) {
    const source = 'https://' + host + '/video/' + id + '/?spm_id_from=123&p=3#comments'
    assert.equal(normalizeCourseVideo(source), page + '?p=3')
  }
})

test('player links preserve the video part and cid through a save and reload', () => {
  for (const source of [player + '&page=2', 'https:' + player + '&p=2']) {
    const saved = normalizeCourseVideo(source + '&cid=345&autoplay=1&isOutside=true')
    assert.equal(saved, page + '?p=2&cid=345')
    assert.equal(normalizeCourseVideo(saved), saved)
  }
  assert.equal(normalizeCourseVideo('//player.bilibili.com/player.html?aid=123&page=5'), 'https://www.bilibili.com/video/av123?p=5')
  assert.equal(normalizeCourseVideo(player + '&page=0&cid=bad'), page)
})

test('rejects lookalike hosts, unsafe protocols, credentials, unsupported paths and invalid IDs', () => {
  for (const source of [
    'https://www.bilibili.com.example.org/video/' + id,
    '//player.bilibili.com.example.org/player.html?bvid=' + id,
    'http:' + player,
    'javascript:alert(1)',
    'data:text/html,example',
    'https://user@www.bilibili.com/video/' + id,
    'https://www.bilibili.com:8443/video/' + id,
    'https://www.bilibili.com/bangumi/play/ep123',
    'https://player.bilibili.com/other.html?bvid=' + id,
    'https://www.youtube.com/embed/abcdefghijk',
    'https://b23.tv/example',
    '//player.bilibili.com/player.html?bvid=BV!',
    'BV12',
    '<iframe src="' + player + '"></iframe><script></script>',
  ]) assert.equal(normalizeCourseVideo(source), undefined, source)
})
