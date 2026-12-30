#!/bin/sh
# Compile with the build host's TypeScript, then bundle an Intel runtime.
# Use a separate browser cache: Playwright's cache keys omit the CPU type.
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
runner=packages/test-runner
target=${1:-"$root/bin/test-runner-mac-x64"}
test "$(uname -s)" = Darwin && test ! -e "$target" || {
  echo '需要 macOS 打包机和新的组件目录。' >&2; exit 1
}
version=$(node -p "require('./$runner/package.json').engines.node")
test "$version" = 22.23.2
# From https://nodejs.org/dist/v22.23.2/SHASUMS256.txt
sha=58e99022c2ff89395576cc7fd4d98cea24bb68081475d5f88b801ee8729fb026
stage=$(mktemp -d "${TMPDIR:-/tmp}/runner-x64.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 1' HUP INT TERM
cache=${ALLSTACK_MAC_X64_CACHE:-"$stage/cache"}
mkdir -p "$cache"
cache=$(cd "$cache" && pwd)
name="node-v$version-darwin-x64"
archive="$cache/$name.tar.gz"
if [ ! -f "$archive" ]; then
  curl -fsSL --proto '=https' --proto-redir '=https' --retry 3 --connect-timeout 20 \
    "https://nodejs.org/dist/v$version/$name.tar.gz" -o "$stage/node.tar.gz"
  printf '%s  %s\n' "$sha" "$stage/node.tar.gz" | shasum -a 256 -c -
  mv "$stage/node.tar.gz" "$archive"
fi
printf '%s  %s\n' "$sha" "$archive" | shasum -a 256 -c -
tar -xzf "$archive" -C "$stage"
node="$stage/$name/bin/node"
test "$("$node" -p 'process.arch')" = x64
npm --prefix "$runner" run build
unset PLAYWRIGHT_DOWNLOAD_HOST PLAYWRIGHT_CHROMIUM_DOWNLOAD_HOST PLAYWRIGHT_FFMPEG_DOWNLOAD_HOST
export PLAYWRIGHT_BROWSERS_PATH="$cache/browsers-x64" PLAYWRIGHT_HOST_PLATFORM_OVERRIDE=mac14
npm_execpath="$stage/$name/bin/npm" "$node" "$runner/bundle.mjs" "$target"
