import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { readFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { test } from 'node:test'

const steps = [
  { action: 'goto', path: '/' },
  { action: 'click', selector: 'button' },
  { action: 'text', selector: '#output', value: '请输入姓名' },
  { action: 'fill', selector: '#name', value: '小林' },
  { action: 'click', selector: 'button' },
  { action: 'text', selector: '#output', value: '报名成功：小林' },
]

async function startFixture(t, variant) {
  const base = new URL(`../../examples/acceptance/browser/${variant}/`, import.meta.url)
  const [page, script] = await Promise.all([
    readFile(new URL('index.html', base)),
    readFile(new URL('app.js', base)),
  ])
  const server = createServer((req, response) => {
    if (req.url === '/app.js') {
      response.writeHead(200, { 'content-type': 'text/javascript' }).end(script)
    } else {
      response.writeHead(200, { 'content-type': 'text/html; charset=UTF-8' }).end(page)
    }
  })
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  t.after(() => server.close())
  return `http://127.0.0.1:${server.address().port}/`
}

function startRunner(t, request, env = {}) {
  const proc = spawn(process.execPath, ['dist/runner.js'], {
    stdio: ['pipe', 'pipe', 'pipe'], env: { ...process.env, ...env },
  })
  t.after(() => {
    if (proc.exitCode === null) proc.stdin.end('cancel\n')
  })
  let output = ''
  let errorOutput = ''
  proc.stdout.on('data', chunk => { output += chunk })
  const browserPID = new Promise((resolve, reject) => {
    proc.stderr.on('data', chunk => {
      errorOutput += chunk
      const pid = errorOutput.match(/chromium:(\d+)\n/)?.[1]
      if (pid) resolve(Number(pid))
    })
    proc.on('error', reject)
  })
  const result = once(proc, 'close').then(([code]) => {
    assert.equal(code, 0, errorOutput)
    return JSON.parse(output)
  })
  proc.stdin.write(JSON.stringify(request) + '\n')
  return { proc, browserPID, result }
}

test('the replay switch rejects an untrusted browser path or a non-replay target', { timeout: 15_000 }, async t => {
  const local = await startFixture(t, 'pass')
  for (const [target, executable] of [
    [local, '/wrong/chromium'],
    [local.replace('127.0.0.1', 'localhost'), '/usr/bin/chromium'],
  ]) {
    const task = startRunner(t, { caseId: 'desktop', target, steps }, { ALLSTACK_REPLAY_CHROMIUM: executable })
    assert.equal((await task.result).status, 'environment_not_ready')
  }
})

test('the submitted page cannot reach another loopback service', { timeout: 15_000 }, async t => {
  let externalRequests = 0
  const external = createServer((_req, res) => {
    externalRequests++
    res.end('unexpected')
  })
  external.listen(0, '127.0.0.1')
  await once(external, 'listening')
  t.after(() => external.close())
  const page = createServer((_req, res) => {
    res.writeHead(200, { 'content-type': 'text/html' }).end(`
      <p id="result">waiting</p>
      <script>
        fetch('http://127.0.0.1:${external.address().port}/', {mode:'no-cors'})
          .catch(() => { document.querySelector('#result').textContent = 'blocked' })
      </script>`)
  })
  page.listen(0, '127.0.0.1')
  await once(page, 'listening')
  t.after(() => page.close())
  const task = startRunner(t, {
    caseId: 'cross-origin', target: `http://127.0.0.1:${page.address().port}/`,
    steps: [{ action: 'exactText', selector: '#result', value: 'blocked' }],
  })
  assert.equal((await task.result).status, 'passed')
  assert.equal(externalRequests, 0)
})

test('Chromium fills a form and observes the correct result', { timeout: 15_000 }, async t => {
  const target = await startFixture(t, 'pass')
  const task = startRunner(t, { caseId: 'good-form', target, steps })
  const result = await task.result
  assert.equal(result.status, 'passed', JSON.stringify(result))
})

test('Chromium detects a broken form handler', { timeout: 15_000 }, async t => {
  const target = await startFixture(t, 'fail')
  const task = startRunner(t, { caseId: 'broken-form', target, steps })
  const result = await task.result
  assert.equal(result.status, 'assertion_failed', JSON.stringify(result))
  assert.equal(result.expected, '报名成功：小林')
  assert.equal(result.actual, '请输入姓名')
})

test('cancellation waits for its own Chromium process to exit', { timeout: 15_000 }, async t => {
  const target = await startFixture(t, 'pass')
  const task = startRunner(t, {
    caseId: 'cancel-form', target,
    steps: [...steps, { action: 'wait', selector: '#never-shown' }],
  })
  const pid = await Promise.race([
    task.browserPID,
    task.result.then(result => assert.fail(JSON.stringify(result))),
  ])
  assert.doesNotThrow(() => process.kill(pid, 0))
  task.proc.stdin.end('cancel\n')
  const result = await task.result
  assert.equal(result.status, 'cancelled', JSON.stringify(result))
  assert.throws(() => process.kill(pid, 0), { code: 'ESRCH' })
})

async function servePage(t, html) {
  const server = createServer((_req, res) => res.writeHead(200, { 'content-type': 'text/html; charset=UTF-8' }).end(html))
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  t.after(() => server.close())
  return 'http://127.0.0.1:' + server.address().port
}

test('responsive cards require rendered columns, mobile layout and keyboard focus', { timeout: 60_000 }, async t => {
  const base = new URL('../../examples/acceptance/layout/pass/', import.meta.url)
  const html = await readFile(new URL('index.html', base), 'utf8')
  const css = await readFile(new URL('style.css', base), 'utf8')
  const sample = html.replace('<link rel="stylesheet" href="style.css">', '<style>' + css + '</style>')
  const flex = '.cards {display:flex;gap:1rem} @media (max-width:640px){ .cards{flex-direction:column} }'
  for (const [variant, reason] of [
    [sample],
    [sample.replace(css, flex)],
    [sample.replace(css, flex + 'a:focus {outline:none;background-color: gold}')],
    [sample.replace('width=device-width', 'width=1024'), 'viewport'],
    [sample.replace('max-width: 640px', 'max-width: 639px'), '640px'],
    [sample.replace('max-width: 640px', 'max-width: 641px'), '641px'],
    [sample.replace('repeat(2', 'repeat(1'), '并排'],
    [sample.replace('padding: 1rem', 'opacity:0'), '隐藏'],
    [sample.replace('</style>', '@media(max-width:390px){body{min-width:480px}}</style>'), '375px'],
    [sample.replace('3px solid navy', 'none'), '焦点'],
    [sample.replace('3px solid navy', '4px solid transparent'), '焦点'],
    [sample.replace('3px solid navy', '3px solid white'), '焦点'],
    [sample.replace('<a href=', '<a tabindex="-1" href='), 'Tab'],
  ]) {
    const target = await servePage(t, variant)
    const result = await startRunner(t, {
      target, caseId: 'cards', steps: [{ action: 'goto', path: '/' }, { action: 'responsiveCards', selector: '.cards' }],
    }).result
    assert.equal(result.status, reason ? 'assertion_failed' : 'passed', JSON.stringify({reason, result}))
    if (reason) assert.ok(result.message.includes(reason), JSON.stringify({reason, result}))
  }
})

test('submitProbe checks actual keyboard submission, live updates and name handling', { timeout: 45_000 }, async t => {
  const form = `<form><input id="name"><button>报名</button></form>
    <p id="output" aria-live="polite"></p>
    <script>
      const msg = document.querySelector('#output')
      document.querySelector('form').onsubmit = e => {
        e.preventDefault()
        const input = document.querySelector('#name')
        msg.textContent = '报名成功：' + input.value.trim()
      }
    </script>`
  for (const [variant, reason] of [
    [form],
    [form.replace('aria-live="polite"', 'role="status"')],
    [form.replace('aria-live="polite"', 'role="status" aria-live="off"'), '读屏'],
    [form.replace('<p ', '<p aria-hidden="true" '), '读屏'],
    [form.replace('e.preventDefault()', 'e.preventDefault();msg.removeAttribute("aria-live")'), '读屏'],
    [form.replace('input.value.trim()', '"小林"'), '文字'],
    [form.replace('input.value.trim()', 'input.value'), '文字'],
  ]) {
    const target = await servePage(t, variant)
    const result = await startRunner(t, {
      target, caseId: 'form', steps: [
        { action: 'liveRegion', selector: '#output' },
        { action: 'submitProbe', selector: '#name', resultSelector: '#output', value: '报名成功：' },
      ],
    }).result
    assert.equal(result.status, reason ? 'assertion_failed' : 'passed', JSON.stringify({reason, result}))
    if (reason) assert.ok(result.message.includes(reason), JSON.stringify({reason, result}))
  }
})
