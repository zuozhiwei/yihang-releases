import { spawnSync } from 'node:child_process'
import { chmod, cp, lstat, mkdir, mkdtemp, rename, rm } from 'node:fs/promises'
import { basename, dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const source = dirname(fileURLToPath(import.meta.url))
const destinationArg = process.argv[2]
const npm = process.env.npm_execpath

if (process.versions.node !== '22.23.2' || !destinationArg || !npm) {
  console.error('请使用 Node.js 22.23.2 运行 npm run bundle -- <新组件目录>')
  process.exit(1)
}

const destination = resolve(destinationArg)
try {
  await lstat(destination)
  throw new Error('组件目标目录已存在，请使用新目录')
} catch (error) {
  if (error.code !== 'ENOENT') throw error
}
await mkdir(dirname(destination), { recursive: true })
const staging = await mkdtemp(join(dirname(destination), '.acceptance-components-'))
try {
  for (const item of ['package.json', 'package-lock.json', 'dist']) {
    await cp(join(source, item), join(staging, item), { recursive: item === 'dist' })
  }
  const nodeName = process.platform === 'win32' ? 'node.exe' : 'node'
  const node = join(staging, nodeName)
  await cp(process.execPath, node)
  if (process.platform !== 'win32') await chmod(node, 0o755)
  const install = spawnSync(process.execPath, [npm, 'ci', '--omit=dev', '--ignore-scripts', '--no-audit', '--no-fund'], {
    cwd: staging, stdio: 'inherit',
  })
  if (install.error) throw install.error
  if (install.status !== 0) throw new Error('安装 Playwright 运行依赖失败')

  // Use the pinned official installer to resolve and prepare the browser. A
  // prepared machine can reuse these exact cache entries for release media.
  const cli = join(staging, 'node_modules', 'playwright', 'cli.js')
  const installArgs = [cli, 'install', '--only-shell', 'chromium']
  const preparation = spawnSync(process.execPath, installArgs, { cwd: staging, stdio: 'inherit' })
  if (preparation.error) throw preparation.error
  if (preparation.status !== 0) throw new Error('准备 Chromium 失败')
  const plan = spawnSync(process.execPath, [...installArgs, '--dry-run'], { cwd: staging, encoding: 'utf8' })
  if (plan.error) throw plan.error
  if (plan.status !== 0) throw new Error('查询匹配的 Chromium 安装目录失败')

  const browserDirectories = Array.from(plan.stdout.matchAll(/^\s*Install location:\s*(.+)$/gm), match => match[1].trim())
  if (browserDirectories.length < 1) throw new Error('未找到匹配的 Chromium 安装目录')
  const browserBundle = join(staging, 'node_modules', 'playwright-core', '.local-browsers')
  await mkdir(browserBundle, { recursive: true })
  for (const directory of browserDirectories) {
    const target = join(browserBundle, basename(directory))
    if (resolve(directory) !== target) {
      await cp(directory, target, { recursive: true, verbatimSymlinks: true })
    }
  }
  await rename(staging, destination)
  console.log(`已准备运行组件 ${basename(destination)}`)
} finally {
  await rm(staging, { recursive: true, force: true })
}
