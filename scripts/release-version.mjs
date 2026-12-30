// Set one release version before building any of the four packages.
import { readFileSync, writeFileSync } from 'node:fs'
import { pathToFileURL } from 'node:url'
import { resolve } from 'node:path'

export function nextVersion(previous, stage, now = new Date()) {
  if (!['beta', 'stable'].includes(stage)) throw new Error('请选择 beta 或 stable')
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: 'Asia/Shanghai', year: '2-digit', month: 'numeric', day: 'numeric',
  }).formatToParts(now)
  const today = ['year', 'month', 'day'].map(key => Number(parts.find(p => p.type === key).value))
  const before = previous.split('-')[0].split('.').map(Number)
  const delta = today.map((n, i) => n - before[i]).find(Boolean)
  if (delta < 0) throw new Error('日期早于上一版本，请检查系统时间')
  const base = today.join('.')
  const last = /-beta\.([1-9]\d*)$/.exec(previous)
  if (!delta && !last) throw new Error('今天已经发过稳定版，请改日再发布')
  if (stage === 'stable') return base
  const sequence = delta ? 1 : Number(last[1]) + 1
  if (sequence >= 65535) throw new Error('当日测试版本号已用尽')
  return base + '-beta.' + sequence
}

if (process.argv[1] && pathToFileURL(resolve(process.argv[1])).href === import.meta.url) {
  const file = new URL('../apps/desktop/frontend/package.json', import.meta.url)
  const lockFile = new URL('./package-lock.json', file)
  const plist = new URL('../deploy/Info-macos.plist', import.meta.url)
  const pkg = JSON.parse(readFileSync(file))
  const lock = JSON.parse(readFileSync(lockFile))
  const original = readFileSync(plist, 'utf8')
  const build = /(<key>CFBundleVersion<\/key>\s*<string>)(\d+)<\/string>/
  const short = /(<key>CFBundleShortVersionString<\/key>\s*<string>)[^<]+<\/string>/
  if (!build.test(original) || !short.test(original) || lock.version !== pkg.version ||
      lock.packages[''].version !== pkg.version) throw new Error('请先核对当前版本与构建号')
  const version = nextVersion(pkg.version, process.argv[2] || 'beta')
  const value = original.replace(short, (_, prefix) => prefix + version.split('-')[0] + '</string>')
    .replace(build, (_, prefix, n) => prefix + (Number(n) + 1) + '</string>')
  lock.version = lock.packages[''].version = pkg.version = version
  writeFileSync(file, JSON.stringify(pkg, null, 2) + '\n')
  writeFileSync(lockFile, JSON.stringify(lock, null, 2) + '\n')
  writeFileSync(plist, value)
  console.log(version)
}
