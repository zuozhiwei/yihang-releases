import { randomBytes, randomInt } from 'node:crypto'
import { setTimeout as pause } from 'node:timers/promises'
import { isDeepStrictEqual } from 'node:util'
import type { Page, Route } from 'playwright'

export type Step = {
  action: string
  selector?: string
  path?: string
  value?: string
  loadingSelector?: string
  loadingText?: string
  assert?: {path?: string, count?: number, equals?: unknown}[]
  field?: string
  resultSelector?: string
}

export class StepFailure extends Error {
  constructor(
    message: string,
    readonly expected: string | null = null,
    readonly actual: string | null = null,
  ) {
    super(message)
  }
}

export function locatorFor(page: Page, selector?: string) {
  if (!selector || selector.length > 512 || /(?:^|>>)\s*(xpath|react|vue)=/i.test(selector)) {
    throw new Error('验收步骤需要有效的元素选择器')
  }
  return page.locator(selector)
}

export async function exactText(page: Page, selector?: string, expected?: string) {
  if (typeof expected !== 'string') throw new Error('精确文本断言需要预期文字')
  const target = locatorFor(page, selector)
  const until = performance.now() + 2500
  let actual = '未找到可见元素'
  do {
    if (await target.isVisible()) {
      actual = await target.innerText({timeout: 250}).catch(() => '未找到元素')
      if (actual.trim() === expected.trim()) return
    }
    await pause(50)
  } while (performance.now() < until)
  throw new StepFailure(selector+' 的可见文字与预期不符', expected.slice(0, 160), actual.slice(0, 160))
}

// Also try a name outside the worked examples and submit from the keyboard.
// Never interpolate any page data or student code into the runner.
export async function submitProbe(page: Page, step: Step) {
  if (!step.resultSelector || !step.value) throw new Error('submitProbe 需要结果区域和提示文字前缀')
  const pick = (choices: string) => choices[randomInt(choices.length)]
  const name = pick('孙李陈赵王周吴钱杨林许秦方夏张黄') + pick('思子晨明晓景云静佳心书星月雪雨林') + pick('凡涵雨言光秋安琳洋川宁然可晴菲清')
  const field = locatorFor(page, step.selector)
  await field.fill('  ' + name + '  ')
  await field.press('Enter')
  await exactText(page, step.resultSelector, step.value + name)
}

// Only traverse properties physically present in the decoded JSON object.
function readField(data: unknown, path?: string): unknown {
  if (!path || path === '$') return data
  for (const key of path.replace(/^\$\./, '').split('.')) {
    if (typeof data !== 'object' || !data || !Object.hasOwn(data, key)) return undefined
    data = (data as Record<string, unknown>)[key]
  }
  return data
}

function checkResponse(data: unknown, checks: Step['assert']) {
  if (!checks?.length) throw new Error('clickGet 需要至少一条 JSON 断言')
  for (const check of checks) {
    const value = readField(data, check.path)
    const byCount = Object.hasOwn(check, 'count')
    if (byCount === Object.hasOwn(check, 'equals')) throw new Error('只可指定 count 或 equals')
    if (byCount ? !Array.isArray(value) || value.length !== check.count : !isDeepStrictEqual(value, check.equals)) {
      // Do not log response bodies, which may include session information.
      throw new StepFailure('查询接口响应不符，请核对 '+(check.path || '响应根节点')+(byCount?' 的条目数':' 的值'))
    }
  }
}

// Reuse only the immediately preceding real JSON response for the same path.
// A probe changes a single existing string in a private copy and never writes
// to the service. A page that displays a hard-coded answer cannot pass it.
const lastJSON = new WeakMap<Page, {url: string, data: unknown}>()
function challenge(page: Page, url: string, field?: string) {
  const previous = lastJSON.get(page)
  if (!field || !previous || previous.url !== url || typeof readField(previous.data, field)!=='string') {
    throw new Error('clickProbe 需要同一请求已验证的字符串字段')
  }
  const data: unknown = structuredClone(previous.data)
  const parts = field.replace(/^\$\./, '').split('.')
  const key = parts.pop()!
  const parent = readField(data, parts.join('.')) as Record<string, unknown>
  const text = '验收样本-' + randomBytes(6).toString('hex')
  parent[key] = text
  return {data, text}
}

export async function clickRequest(page: Page, origin: URL, step: Step) {
  if (!step.path || !/^\/(?!\/)/.test(step.path)) throw new Error('验收请求需要站内路径')
  const expected = new URL(step.path, origin)
  if (expected.origin !== origin.origin || expected.username || expected.password || expected.hash) {
    throw new Error('只可观察所选站点的请求')
  }
  const matches = (u: URL) => u.origin === expected.origin && !u.username && !u.password &&
    u.pathname === expected.pathname && [...expected.searchParams].every(([key, value]) =>
      u.searchParams.getAll(key).length === 1 && u.searchParams.get(key) === value)
  let intercepted: Route | undefined
  const receive = async (route: Route) => {
    const request = route.request()
    if (intercepted || request.method() !== 'GET' || !['fetch', 'xhr'].includes(request.resourceType()) ||
        request.frame() !== page.mainFrame()) {
      return route.fallback()
    }
    intercepted = route
  }
  // Hold the response until the page shows its loading state, even on a fast
  // loopback connection. The listener covers only this click and the chosen URL.
  await page.route(matches, receive)
  try {
    await locatorFor(page, step.selector).click()
    const until = performance.now() + 3000
    while (!intercepted && performance.now() < until) await pause(30)
    if (!intercepted) throw new StepFailure('点击后未发出预期的同源 GET 请求，请检查事件和查询参数', step.path)
    const route: Route = intercepted
    if (step.loadingSelector) await exactText(page, step.loadingSelector, step.loadingText)
    if (step.action === 'click503') {
      await route.fulfill({status: 503, json: {error: 'service unavailable'}})
    } else if (step.action === 'clickProbe') {
      const probe = challenge(page, route.request().url(), step.field)
      await route.fulfill({status: 200, json: probe.data})
      await exactText(page, step.resultSelector, probe.text)
    } else {
      await route.fallback()
      const response = await route.request().response()
      if (!response || response.status() !== 200) {
        throw new StepFailure('查询接口应返回 HTTP 200，请检查接口和开发代理', '200', String(response?.status() ?? '无响应'))
      }
      await response.finished()
      if ((await route.request().sizes()).responseBodySize > 1024 * 1024) throw new StepFailure('接口响应超过 1 MiB')
      const body = await response.body()
      if (body.length > 1024 * 1024) throw new StepFailure('接口响应超过 1 MiB')
      let data: unknown
      try { data = JSON.parse(body.toString('utf8')) }
      catch { throw new StepFailure('接口没有返回 JSON，请检查 /api 的代理设置') }
      checkResponse(data, step.assert)
      lastJSON.set(page, {url: route.request().url(), data})
    }
  } finally {
    await page.unroute(matches, receive)
    if (intercepted) await intercepted.abort().catch(() => undefined)
  }
}
