// Run only in the disposable, offline build image, separate from the checker.
// Both dependencies and configuration belong to that image. No npm command,
// student build hook, Vite configuration, postcss configuration or .env is run.
import { mkdir, readdir, lstat } from 'node:fs/promises'
import { isAbsolute, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { build } from 'vite'
import vue from '@vitejs/plugin-vue'
import * as compiler from 'vue/compiler-sfc'

const [source, output] = process.argv.slice(2)

async function compile() {
  if (!source || !output || !isAbsolute(source) || !isAbsolute(output)) throw new Error('expected absolute input and output paths')
  for (const name of ['index.html', 'package.json']) {
    const info = await lstat(join(source, name))
    if (!info.isFile()) throw new Error('incomplete Vue source')
  }
  await mkdir(output, {recursive: true})
  if ((await readdir(output)).length !== 0) throw new Error('output directory is not empty')
  const runtime = fileURLToPath(import.meta.resolve('vue/dist/vue.runtime.esm-bundler.js'))
  const result = await build({
    root: source,
    configFile: false,
    envFile: false,
    logLevel: 'silent',
    clearScreen: false,
    cacheDir: '/tmp/vue-cache',
    css: {postcss: {plugins: []}},
    resolve: {alias: [
      {find: /^vue$/, replacement: runtime},
      {find: '@', replacement: join(source, 'src')},
    ]},
    plugins: [vue({compiler})],
    build: {
      outDir: output, emptyOutDir: false, sourcemap: false,
      reportCompressedSize: false, minify: false, cssMinify: false,
    },
  })
  // Reject a bare prebuilt page with a package manifest and no Vue source.
  const modules = [result].flat().flatMap(r => r.output)
    .flatMap(chunk => chunk.type === 'chunk' ? Object.keys(chunk.modules) : [])
  if (!modules.some(name => name.startsWith(source + '/') && /\.vue(?:\?|$)/.test(name))) {
    throw new Error('the submitted entry does not import a Vue component')
  }
}

try {
  await compile()
} catch {
  // Do not reflect the contents of a student's file or compiler messages.
  console.error('Vue 构建失败，请提交 index.html、package.json 及入口引用的 Vue 组件，检查源码和依赖。')
  process.exitCode = 1
}
