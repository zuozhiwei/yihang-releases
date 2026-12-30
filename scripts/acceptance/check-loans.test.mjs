// node --test scripts/acceptance/check-loans.test.mjs
// Only the temporary script copy talks to our ephemeral test server.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const source = await readFile(new URL('./check-loans.mjs', import.meta.url), 'utf8')

async function exercise(t, fault = '') {
  const dir = await mkdtemp(join(tmpdir(), 'test-loans-'))
  const filename = join(dir, 'loan-check.json')
  t.after(() => rm(dir, { recursive: true, force: true }))
  if (fault === 'stale') await writeFile(filename, 'old')

  let requests = 0, stock = 1, key, returns = 0, restarted = false
  let server, serverError
  const token = user => 'token-' + user + (restarted ? '-new' : '')
  const loan = () => ({id: 47, bookId: 33, status: returns ? 'returned' : 'borrowed'})
  async function respond(req, res) {
    requests++
    const url = new URL(req.url, 'http://127.0.0.1')
    const send = (status, data = {}) => res.writeHead(status, {'Content-Type':'application/json'}).end(JSON.stringify(data))
    let raw = ''
    for await (const chunk of req) raw += chunk
    const body = raw && JSON.parse(raw)
    if (url.pathname === '/api/login') {
      assert.equal(req.method, 'POST')
      assert.match(body.username, /^reader_[ab]$/)
      assert.equal(body.password, 'practice-only')
      return send(200, { accessToken: token(body.username) })
    }
    if (url.pathname === '/api/books') {
      assert.equal(req.method, 'GET')
      assert.equal(url.searchParams.get('keyword'), '联调练习')
      return send(200, { items: [{id: 33, title: '联调练习', stock}] })
    }
    if (req.headers.authorization === 'Bearer ' + token('reader_b')) {
      assert.equal(req.method + ' ' + url.pathname, 'GET /api/loans/47')
      return fault === 'permission' ? send(200, loan()) : send(403)
    }
    assert.equal(req.headers.authorization, 'Bearer ' + token('reader_a'))
    if (req.method === 'POST' && url.pathname === '/api/loans') {
      assert.deepEqual(body, { bookId: 33 })
      const current = req.headers['idempotency-key']
      assert.ok(current)
      if (!key) {
        key = current
        stock--
        return send(201, loan())
      }
      if (key === current) return send(200, { ...loan(), id: fault === 'retry' ? 48 : 47 })
      return send(fault === 'conflict' ? 201 : 409, loan())
    }
    if (req.method === 'GET' && url.pathname === '/api/loans/47') {
      if (restarted && fault === 'lost') return send(404)
      return send(200, loan())
    }
    assert.equal(req.method + ' ' + url.pathname, 'POST /api/loans/47/return')
    if (!returns || fault === 'double') stock++
    returns++
    return send(200, loan())
  }
  const start = async port => {
    server = createServer((req, res) => respond(req, res).catch(error => {
      serverError = error
      res.writeHead(500).end()
    }))
    server.listen(port, '127.0.0.1')
    await once(server, 'listening')
  }
  const stop = async () => {
    if (!server?.listening) return
    const closed = once(server, 'close')
    server.close()
    server.closeAllConnections()
    await closed
  }
  t.after(stop)
  await start(0)
  const port = server.address().port
  assert.notEqual(port, 8091)
  assert.match(source, /^const port = 8091$/m)
  await writeFile(join(dir, 'test.mjs'), source.replace(/^const port = 8091$/m, 'const port = ' + port))
  const child = spawn(process.execPath, ['test.mjs'], {cwd: dir, env: {}, timeout: 12000})
  const done = once(child, 'close')
  t.after(() => { if (child.exitCode == null) child.kill() })
  let prompt = '', errors = ''
  child.stdout.setEncoding('utf8')
  child.stderr.setEncoding('utf8').on('data', data => { errors += data })
  for await (const chunk of child.stdout) {
    prompt += chunk
    if (prompt.includes('输入 yes')) {
      child.stdin.write(fault === 'cancel' ? 'no\n' : 'yes\n')
    } else if (prompt.includes('停止后端')) {
      if (fault !== 'listening') await stop()
      child.stdin.write('\n')
    } else if (prompt.includes('只重启后端')) {
      restarted = true
      await start(port)
      child.stdin.write('\n')
    } else continue
    prompt = ''
  }
  const [code] = await done
  if (serverError) throw serverError
  assert.equal(code, fault ? 1 : 0, errors)
  if (fault === 'stale' || fault === 'cancel') assert.equal(requests, 0)
  if (fault === 'stale') assert.equal(await readFile(filename, 'utf8'), 'old')
  else if (fault) await assert.rejects(readFile(filename), {code:'ENOENT'})
  else {
    assert.ok(restarted)
    assert.equal(returns, 2)
    assert.deepEqual(JSON.parse(await readFile(filename, 'utf8')), {
      bookId:33, ids:[47,47,47], stocks:[1,0,0,0,1,1,1], denied:403, conflict:409, afterRestart:'returned',
    })
  }
  if (['retry', 'conflict', 'permission'].includes(fault)) {
    assert.equal(returns, 1, 'failed test did not return its own loan')
    assert.equal(stock, 1)
  }
  return errors
}

test('real script verifies borrow, retry, conflict, reader isolation, two returns and restart', t => exercise(t))
for (const [fault, message] of [
  ['cancel', '已取消'], ['stale', '移走旧的'], ['retry', '原记录'],
  ['conflict', '409'], ['permission', '403'], ['double', '库存'],
  ['listening', '仍在监听'], ['lost', '404'],
]) {
  test('rejects ' + fault + ' without a passing report', async t => {
    const errors = await exercise(t, fault)
    assert.ok(errors.includes(message), errors)
  })
}
