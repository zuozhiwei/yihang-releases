#!/bin/sh
# Cross-prepare the Windows x64 assessment runtime on a macOS/Linux build host.
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
source_dir="$root/packages/test-runner"
target=${1:-"$root/bin/test-runner-win-x64"}
if [ -e "$target" ] || [ -L "$target" ]; then
  printf '%s\n' '组件目标目录已存在，请选择新目录。' >&2
  exit 1
fi
mkdir -p "$(dirname -- "$target")"
stage=$(mktemp -d "$(dirname -- "$target")/.runner-win64.XXXXXX")
stage=$(cd "$stage" && pwd)
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 1' HUP INT TERM
runner="$stage/runner"
mkdir "$runner"
version=$(node -p "require(process.argv[1]).engines.node" "$source_dir/package.json")
if [ "$version" != '22.23.2' ] || [ "$(node -p 'process.versions.node')" != "$version" ]; then
  printf '%s\n' '请核对构建环境和 Windows 组件使用的 Node.js 22.23.2 及其官方校验值。' >&2
  exit 1
fi
# Official hashes from https://nodejs.org/dist/v22.23.2/SHASUMS256.txt.
node_zip_sha=1177b4137ba5adaa56354ae40f1080c7450e8ae09cecb47da459d1c52ac99f97
node_exe_sha=0d0f5e39f9f3d9587bc19f73eab3c2c9c4903fd02d6dbf9c853dd81b3d95fad4
cache=${ALLSTACK_WINDOWS_RUNNER_CACHE:-"$stage/cache"}
mkdir -p "$cache"
cache=$(cd "$cache" && pwd)
node_dist="node-v$version-win-x64"
archive="$cache/$node_dist.zip"
if [ ! -f "$archive" ]; then
  curl --fail --show-error --silent --location --proto '=https' --retry 3 --connect-timeout 20 \
    "https://nodejs.org/dist/v$version/$node_dist.zip" -o "$stage/node.zip"
  printf '%s  %s\n' "$node_zip_sha" "$stage/node.zip" | shasum -a 256 -c -
  mv "$stage/node.zip" "$archive"
fi
printf '%s  %s\n' "$node_zip_sha" "$archive" | shasum -a 256 -c -
unzip -p "$archive" "$node_dist/node.exe" > "$runner/node.exe"
unzip -p "$archive" "$node_dist/LICENSE" > "$runner/node-LICENSE.txt"
printf '%s  %s\n' "$node_exe_sha" "$runner/node.exe" | shasum -a 256 -c -

# Compile in an isolated project so the pre-existing Mac runner stays intact.
compiler="$stage/compiler"
mkdir "$compiler"
cp "$source_dir/package.json" "$source_dir/package-lock.json" "$source_dir/tsconfig.json" "$compiler/"
cp -R "$source_dir/src" "$compiler/"
npm --prefix "$compiler" ci --include=dev --ignore-scripts --no-audit --no-fund --registry=https://registry.npmjs.org/
npm --prefix "$compiler" run build -- --outDir "$runner/dist"
cp "$source_dir/package.json" "$source_dir/package-lock.json" "$runner/"
npm --prefix "$runner" ci --omit=dev --ignore-scripts --no-bin-links --no-audit --no-fund --registry=https://registry.npmjs.org/
unset PLAYWRIGHT_DOWNLOAD_HOST PLAYWRIGHT_CHROMIUM_DOWNLOAD_HOST PLAYWRIGHT_FFMPEG_DOWNLOAD_HOST
export PLAYWRIGHT_BROWSERS_PATH="$cache/browsers"
export PLAYWRIGHT_HOST_PLATFORM_OVERRIDE=win64
export PLAYWRIGHT_SKIP_BROWSER_GC=1
# The host cannot run Windows browser dependency probes.
export PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS=1
node "$runner/node_modules/playwright/cli.js" install --only-shell chromium
node - "$runner" <<'JS'
const {cpSync, mkdirSync, openSync, readSync, closeSync} = require('node:fs')
const {join} = require('node:path')
const root = process.argv[2]
const core = join(root, 'node_modules', 'playwright-core')
const {browsers} = require(join(core, 'browsers.json'))
const output = join(core, '.local-browsers')
mkdirSync(output, {recursive: true})
function verifyWindowsX64(filename) {
  const handle = openSync(filename, 'r')
  const header = Buffer.alloc(4096)
  readSync(handle, header)
  closeSync(handle)
  const pe = header.readUInt32LE(60)
  if (header.readUInt16LE(0) !== 0x5a4d || header.readUInt32LE(pe) !== 0x4550 ||
      header.readUInt16LE(pe+4) !== 0x8664 || header.readUInt16LE(pe+24) !== 0x20b)
    throw new Error('组件架构不匹配 ' + filename)
}
verifyWindowsX64(join(root, 'node.exe'))
for (const [name, exe] of [['chromium-headless-shell', 'chrome-headless-shell-win64/chrome-headless-shell.exe'], ['ffmpeg', 'ffmpeg-win64.exe']]) {
  const {revision} = browsers.find(item => item.name === name)
  const directory = name.replaceAll('-', '_') + '-' + revision
  const source = join(process.env.PLAYWRIGHT_BROWSERS_PATH, directory)
  verifyWindowsX64(join(source, exe))
  cpSync(source, join(output, directory), {recursive: true})
  console.log('Windows x64', directory)
}
JS
mv "$runner" "$target"
printf '已准备 Windows x64 网页验收组件 %s\n' "$target"
