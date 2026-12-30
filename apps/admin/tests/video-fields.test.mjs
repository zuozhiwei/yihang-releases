import assert from 'node:assert/strict'
import test from 'node:test'
import { readVideoFields } from '../src/video-fields.ts'

function rows(...items) {
  const form = new FormData()
  for (const [source, title = ''] of items) {
    form.append('videoSource', source)
    form.append('videoTitle', title)
  }
  return form
}

const page = 'https://www.bilibili.com/video/BV1ab2cd3ef4'
const old = {title: '旧教程', url: 'https://www.bilibili.com/bangumi/play/ep123'}

test('each nonempty row passes the full source to the shared parser and saves only its normalized link', () => {
  const code = '<iframe\n src="//player.bilibili.com/player.html?bvid=BV1ab2cd3ef4&page=2"\n></iframe>'
  const links = new Map([[code, page + '?p=2'], ['BV1ab2cd3ef4', page]])
  const form = rows(['  ' + code + '\n', ' 第二集 '], [' '], ['BV1ab2cd3ef4'])
  const {videos, errors} = readVideoFields(form, undefined, source => links.get(source))
  assert.deepEqual(errors, ['', '', ''])
  assert.deepEqual(videos, [
    {title: '第二集', url: page + '?p=2'},
    {title: '教学视频', url: page},
  ])
})

test('clearing the last row removes a saved video while forms without an editor retain old data', () => {
  const reject = () => assert.fail('No new source to normalize')
  assert.deepEqual(readVideoFields(rows(['']), [old], reject).videos, [])
  assert.deepEqual(readVideoFields(rows(), [old], reject).videos, [old])
  assert.deepEqual(readVideoFields(rows([old.url, '新标题']), [old], reject).videos, [{...old, title: '新标题'}])
})

test('reports missing and rejected sources next to their own row and validates replacement links', () => {
  const form = rows(['', '只有标题'], [old.url, old.title], ['<iframe src="https://example.com"></iframe>'], ['https://b23.tv/example'])
  const {videos, errors} = readVideoFields(form, [old], () => undefined)
  assert.match(errors[0], /请填写/)
  assert.equal(errors[1], '')
  assert.match(errors[2], /无法识别/)
  assert.match(errors[3], /短链接/)
  assert.deepEqual(videos, [old])
})
