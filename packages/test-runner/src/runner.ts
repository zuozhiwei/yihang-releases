import { createInterface } from 'node:readline'
import { readFileSync } from 'node:fs'
import { networkInterfaces } from 'node:os'
import { chromium, errors, type BrowserServer, type Page } from 'playwright'

import { clickRequest, exactText, locatorFor, StepFailure, submitProbe, type Step } from './checks.js'
import { liveRegion, responsiveCards } from './presentation.js'

type Request = {
  caseId: string
  target: string
  steps: Step[]
}

type Status = 'passed' | 'assertion_failed' | 'environment_not_ready' | 'timeout' | 'runner_error' | 'cancelled'

type Result = {
  caseId: string
  status: Status
  message: string
  expected: string | null
  actual: string | null
  durationMs: number
  details: string
}

const nodeVersion = '22.23.2'

// Replay runs under an outer, disposable Linux container. Chromium cannot
// create another user namespace under Docker's default seccomp policy.
// Never enable this launch mode via a submitted rule or on a desktop host.
function replayBrowser(target: URL): string | undefined {
  const executable = process.env.ALLSTACK_REPLAY_CHROMIUM
  if (!executable) return
  if (process.platform !== 'linux' || !process.getuid?.() ||
      executable !== '/usr/bin/chromium' || target.protocol !== 'http:' || target.hostname !== '127.0.0.1') {
    throw new Error('网页复验必须在隔离容器中运行')
  }
  const status = readFileSync('/proc/self/status', 'utf8')
  const readOnlyRoot = readFileSync('/proc/self/mountinfo','utf8').split('\n').some(line => {
    const fields = line.split(' ')
    return fields[4] === '/' && fields[5].split(',').includes('ro')
  })
  const network = Object.values(networkInterfaces()).flat()
  if (!readOnlyRoot || !/^NoNewPrivs:\s+1$/m.test(status) || !/^Seccomp:\s+2$/m.test(status) ||
      !/^CapEff:\s+0+$/m.test(status) || !/^CapBnd:\s+0+$/m.test(status) ||
      !network.length || network.some(n => !n?.internal)) {
    throw new Error('网页复验容器缺少隔离限制')
  }
  return executable
}
const maxMessageBytes = 256 * 1024
const input = createInterface({ input: process.stdin, terminal: false })
const started = performance.now()
let request: Request | undefined
let launching: Promise<BrowserServer> | undefined
let browserServer: BrowserServer | undefined
let cancelling = false
let reported = false

function report(status: Status, message: string, details = '', expected: string | null = null, actual: string | null = null) {
  if (reported) return
  reported = true
  const result: Result = {
    caseId: request?.caseId ?? '', status, message, expected, actual,
    durationMs: Math.round(performance.now() - started), details,
  }
  process.stdout.write(JSON.stringify(result) + '\n')
}

async function stopBrowser() {
  await (browserServer ? Promise.resolve(browserServer) : launching)?.then(server => server.kill()).catch(() => undefined)
}

async function cancel() {
  if (cancelling || reported) return
  cancelling = true
  await stopBrowser()
  report('cancelled', '本次网页验收已取消')
  input.close()
  process.stdin.pause()
}

process.on('SIGINT', () => void cancel())
process.on('SIGTERM', () => void cancel())
input.on('line', line => {
  if (request || cancelling) {
    if (line === 'cancel') void cancel()
    return
  }
  if (Buffer.byteLength(line) > maxMessageBytes) {
    report('runner_error', '网页验收参数超出大小限制')
    input.close()
    return
  }
  try {
    request = JSON.parse(line) as Request
  } catch {
    report('runner_error', '网页验收参数格式错误')
    input.close()
    return
  }
  void run(request)
})
input.on('close', () => void cancel())

function selectedUrl(target: URL, path: string | undefined): URL {
  const next = path === undefined || path === '' ? target : new URL(path, target)
  if (next.origin !== target.origin || next.username || next.password) {
    throw new Error('验收步骤只能访问所选地址')
  }
  return next
}

function bounded(value: string): string {
  return Array.from(value).slice(0, 160).join('')
}

async function executeStep(page: Page, origin: URL, step: Step) {
  const getLocator = () => locatorFor(page, step.selector)
  switch (step.action) {
    case 'goto': {
      const response = await page.goto(selectedUrl(origin, step.path).href, { waitUntil: 'domcontentloaded' })
      if (response && response.status() >= 400) {
        throw new StepFailure('页面返回错误状态', 'HTTP < 400', String(response.status()))
      }
      break
    }
    case 'clickGet':
    case 'clickProbe':
    case 'click503':
      await clickRequest(page, origin, step)
      break
    case 'liveRegion':
      await liveRegion(getLocator())
      break
    case 'responsiveCards':
      await responsiveCards(page, getLocator())
      break
    case 'submitProbe':
    case 'clickStay': {
      let navigated = false
      const onNavigate = (frame: ReturnType<Page['mainFrame']>) => {
        if (frame === page.mainFrame()) navigated = true
      }
      page.on('framenavigated', onNavigate)
      try {
        if (step.action === 'submitProbe') await submitProbe(page, step)
        else await getLocator().click()
        if (navigated) throw new StepFailure('提交时页面发生跳转，请阻止表单的默认导航')
      } finally {
        page.off('framenavigated', onNavigate)
      }
      break
    }
    case 'exactText':
      await exactText(page, step.selector, step.value)
      break
    case 'click':
      await getLocator().click()
      break
    case 'fill':
      await getLocator().fill(step.value ?? '')
      break
    case 'select':
      await getLocator().selectOption(step.value ?? '')
      break
    case 'wait':
    case 'visible':
      await getLocator().waitFor({ state: 'visible' })
      break
    case 'text': {
      if (step.value === undefined) throw new Error('文本断言需要预期文字')
      const locator = getLocator()
      const literal = step.value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
      try {
        await locator.filter({ hasText: new RegExp(literal) }).waitFor()
      } catch (error) {
        if (!(error instanceof errors.TimeoutError)) throw error
        const actual = await locator.innerText({ timeout: 300 }).catch(() => '未找到元素')
        throw new StepFailure('元素未显示预期文字', step.value, bounded(actual))
      }
      break
    }
    case 'url': {
      const expected = selectedUrl(origin, step.path ?? step.value).href
      try {
        await page.waitForURL(expected, { timeout: 3_000 })
      } catch (error) {
        if (!(error instanceof errors.TimeoutError)) throw error
        throw new StepFailure('页面地址与预期不符', bounded(expected), bounded(page.url()))
      }
      break
    }
    default:
      throw new Error('验收规则使用了不支持的网页操作')
  }
}

async function run(task: Request) {
  let stepIndex = -1
  let outcome: [Status, string, string?, (string | null)?, (string | null)?] = ['passed', '网页交互检查通过']
  try {
    if (process.versions.node !== nodeVersion &&
        !(process.env.ALLSTACK_REPLAY_CHROMIUM && process.versions.node.startsWith('22.'))) {
      return report('environment_not_ready', `请准备 Node.js ${nodeVersion} 运行组件`)
    }
    if (!task || typeof task.caseId !== 'string' || !Array.isArray(task.steps) ||
        task.steps.length === 0 || task.steps.length > 40) {
      return report('runner_error', '网页验收步骤缺失或过多')
    }
    const target = new URL(task.target)
    if (!['http:', 'https:'].includes(target.protocol) || target.username || target.password) {
      return report('runner_error', '网页验收需要 HTTP 或 HTTPS 地址')
    }
    if (cancelling) return
    const executablePath = replayBrowser(target)
    launching = chromium.launchServer({
      headless: true, executablePath, chromiumSandbox: !executablePath, timeout: 6_000,
      handleSIGINT: false, handleSIGTERM: false, handleSIGHUP: false,
    })
    browserServer = await launching
    process.stderr.write(`chromium:${browserServer.process().pid}\n`)
    if (cancelling) return
    const browser = await chromium.connect(browserServer.wsEndpoint(), { timeout: 5_000 })
    const context = await browser.newContext({ serviceWorkers: 'block', acceptDownloads: false })
    await context.route('**/*', route => {
      const url = new URL(route.request().url())
      return url.origin === target.origin ? route.continue() : route.abort()
    })
    await context.routeWebSocket('**/*', socket => {
      const url = new URL(socket.url())
      const scheme = url.protocol === 'wss:' ? 'https:' : 'http:'
      if (`${scheme}//${url.host}` === target.origin) socket.connectToServer()
      else void socket.close()
    })
    const page = await context.newPage()
    page.setDefaultTimeout(3_000)
    page.setDefaultNavigationTimeout(5_000)
    if (task.steps[0].action !== 'goto') {
      await executeStep(page, target, { action: 'goto' })
    }
    const announcements = new Set<string>()
    for (const [index, step] of task.steps.entries()) {
      if (cancelling) return
      stepIndex = index
      await executeStep(page, target, step)
      if (step.action === 'liveRegion' && step.selector) announcements.add(step.selector)
      // A form may replace the original node when submitting the result.
      const output = step.action === 'exactText' ? step.selector : step.action === 'submitProbe' ? step.resultSelector : undefined
      if (output && announcements.has(output)) await liveRegion(locatorFor(page, output))
    }
  } catch (error) {
    if (cancelling) return
    const details = stepIndex >= 0 ? `第 ${stepIndex + 1} 个网页验收步骤` : ''
    if (error instanceof StepFailure) {
      outcome = ['assertion_failed', error.message, details, error.expected, error.actual]
    } else if (error instanceof errors.TimeoutError && stepIndex >= 0 && task.steps[stepIndex].action !== 'goto') {
      const action = task.steps[stepIndex].action
      const status = ['wait', 'visible', 'text'].includes(action) ? 'assertion_failed' : 'timeout'
      outcome = [status, '在时限内未找到可操作的元素或预期状态', details]
    } else if (error instanceof errors.TimeoutError) {
      outcome = ['timeout', '打开页面或启动浏览器超时', details]
    } else if (error instanceof Error && /net::ERR_(CONNECTION|NAME_NOT_RESOLVED|ADDRESS_UNREACHABLE|CERT_)/.test(error.message)) {
      outcome = ['environment_not_ready', '无法打开项目页面，请先启动项目并核对地址', details]
    } else if (error instanceof Error && /executable doesn't exist|chromium headless shell installation/i.test(error.message)) {
      outcome = ['environment_not_ready', 'Chromium 组件未准备，请先安装锁定版本']
    } else if (!browserServer) {
      outcome = ['environment_not_ready', '无法启动隔离 Chromium，请检查组件和系统依赖', details]
    } else {
      outcome = ['runner_error', '网页操作失败，请检查页面和验收规则', details]
    }
  } finally {
    if (!cancelling) {
      await browserServer?.close().catch(async () => stopBrowser())
      report(...outcome)
    }
    input.close()
    process.stdin.pause()
  }
}
