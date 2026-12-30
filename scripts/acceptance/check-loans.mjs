// 只访问本机专用练习服务。两个固定演示账号都不能使用真实密码。
import { randomUUID } from 'node:crypto'
import { createInterface } from 'node:readline/promises'
import { lstat, writeFile } from 'node:fs/promises'
import { createConnection } from 'node:net'

const port = 8091
const terminal = createInterface({input: process.stdin, output: process.stdout})
const ensure = (ok, message) => { if (!ok) throw Error(message) }
async function call(path, token, body, key, expected = [200]) {
  const response = await fetch('http://127.0.0.1:' + port + '/api/' + path, {
    method: body == null ? 'GET' : 'POST', redirect: 'error', signal: AbortSignal.timeout(5000),
    headers: { 'Content-Type': 'application/json', ...(token && {Authorization: 'Bearer ' + token}),
               ...(key && {'Idempotency-Key': key}) },
    body: body == null ? undefined : JSON.stringify(body)
  })
  const status = response.status
  ensure(expected.includes(status), path + ' 返回 HTTP ' + status + '，预期 ' + expected.join(' 或 '))
  if (status >= 400) { await response.body?.cancel(); return {status} }
  const data = await response.json()
  return {status, data}
}

async function login(username) {
  const {data} = await call('login', null, {username, password:'practice-only'})
  ensure(typeof data.accessToken === 'string' && data.accessToken.length, '请检查登录接口的 accessToken。')
  return data.accessToken
}

async function stock() {
  const {data} = await call('books?page=1&size=10&keyword=' + encodeURIComponent('联调练习'))
  const books = data.items.filter(book => book.title === '联调练习')
  ensure(books.length === 1 && Number.isSafeInteger(books[0].id) && books[0].id > 0, '请在练习库中准备唯一一本《联调练习》，编号为正整数。')
  return books[0]
}

async function stopped() {
  return new Promise(resolve => {
    const s = createConnection({host: '127.0.0.1', port, timeout: 2000})
    s.on('connect', () => { s.destroy(); resolve(false) })
    s.on('timeout', () => { s.destroy(); resolve(false) })
    s.on('error', e => resolve(e.code === 'ECONNREFUSED'))
  })
}

async function run() {
  // An old report must not trigger another real loan before the final write
  // fails. Keep the exclusive write as well in case a file appears mid-run.
  const previous = await lstat('loan-check.json').catch(error => {
    if (error.code !== 'ENOENT') throw error
  })
  ensure(!previous, '请移走旧的 loan-check.json，再运行一次。')
  const answer = await terminal.question('仅用于本机 8091 的练习库。会实际借还《联调练习》并留下记录。确认后输入 yes 并按回车。')
  ensure(answer === 'yes', '已取消，未访问练习服务。')
  const a = await login('reader_a'), b = await login('reader_b')
  ensure(a !== b, '两个账号不能拿到同一个令牌。')
  const book = await stock(), bookId = book.id
  ensure(book.stock === 1, '开始前《联调练习》应有 1 册。')
  const stocks = [book.stock], key = randomUUID()
  async function count(want) {
    const current = await stock()
    ensure(current.id === bookId && current.stock === want, '检查库存变化，本次预期为 ' + want + '。')
    stocks.push(current.stock)
  }
  const loan = await call('loans', a, {bookId}, key, [201])
  const id = loan.data.id
  ensure(Number.isSafeInteger(id) && id > 0, '未取到有效借阅编号，请在练习库检查并归还这笔借阅。')
  const detail = 'loans/' + id
  const giveBack = () => call(detail + '/return', a, {})
  let returned = false
  const ids = [id]
  let denied, conflict
  try {
    ensure(loan.data.bookId === bookId && loan.data.status === 'borrowed', '借阅响应中的书号或状态不符。')
    await count(0)
    const retry = await call('loans', a, {bookId}, key, [200,201])
    ensure(retry.data.id === id && retry.data.bookId === bookId && retry.data.status === 'borrowed', '重复借阅应返回原记录。')
    ids.push(retry.data.id)
    await count(0)
    conflict = (await call('loans', a, {bookId}, randomUUID(), [409])).status
    await count(0)
    const mine = (await call(detail, a)).data
    ensure(mine.id === id && mine.bookId === bookId && mine.status === 'borrowed', '读者 A 应能查询刚借的书。')
    denied = (await call(detail, b, null, null, [403,404])).status
    for (let i=0; i<2; i++) {
      const result = await giveBack()
      ensure(result.data.status === 'returned', '两次归还都应返回 returned。')
      returned = true
      await count(1)
    }
  } finally {
    if (!returned) {
      try { await giveBack() } catch { console.error('自动归还失败，请检查借阅编号 ' + id) }
    }
  }
  await terminal.question('借还和权限检查通过。请在另一个终端停止后端，再按回车。')
  ensure(await stopped(), '8091 仍在监听，未确认服务停止。')
  await terminal.question('只重启后端，不要重建数据库。启动完成后按回车。')
  const record = (await call(detail, await login('reader_a'))).data
  ensure(record.id === id && record.bookId === bookId && record.status === 'returned', '重启后请核对原记录和归还状态。')
  ids.push(record.id)
  await count(1)
  const report = {bookId, ids, stocks, denied, conflict, afterRestart:record.status}
  await writeFile('loan-check.json', JSON.stringify(report) + '\n', {flag:'wx'})
  console.log('已生成 loan-check.json。回到学习器，选中本关文件夹，点“开始验收”。')
}

try { await run() } catch (error) {
  console.error(error.code==='EEXIST' ? '请移走旧的 loan-check.json，再运行一次。' : error.message)
  process.exitCode = 1
} finally { terminal.close() }
