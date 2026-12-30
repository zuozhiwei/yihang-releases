#!/bin/sh
set -eu

if [ "$(uname -s)" != 'Darwin' ]; then
  printf '%s\n' '请在目标架构的 macOS 打包机执行此脚本。' >&2
  exit 1
fi

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
output=${ALLSTACK_PACKAGE_OUTPUT:-"$root/bin/一行.app"}
if [ -e "$output" ]; then
  printf '应用产物已存在，请改用新路径。 %s\n' "$output" >&2
  exit 1
fi
components=${ALLSTACK_PACKAGE_COMPONENTS:-}
if [ -n "$components" ] && { [ ! -x "$components/node" ] || [ ! -f "$components/dist/runner.js" ]; }; then
  printf '%s\n' '组件目录应由 test-runner 的 bundle 命令生成。' >&2
  exit 1
fi
if [ -n "$components" ]; then
  components=$(CDPATH='' cd -- "$components" && pwd)
fi
arch=${ALLSTACK_MAC_ARCH:-$(uname -m)}
case "$arch" in
  arm64) goarch=arm64; cpu=arm64 ;;
  x64|x86_64) goarch=amd64; cpu=x86_64 ;;
  *) echo '请选择 arm64 或 x64。' >&2; exit 1 ;;
esac
if [ -n "$components" ]; then
  browsers="$components/node_modules/playwright-core/.local-browsers"
  for file in "$components/node" "$browsers"/chromium_headless_shell-*/chrome-headless-shell-mac-*/chrome-headless-shell "$browsers"/ffmpeg-*/ffmpeg-mac; do
    lipo -verify_arch "$cpu" "$file" || { echo "验收组件架构与 $cpu 不符或文件缺失 $file" >&2; exit 1; }
  done
fi
api=${ALLSTACK_PACKAGE_API:-}
tags=production
if [ "${ALLSTACK_OFFICIAL:-}" = 1 ]; then
  api=
  tags=production,official
fi
catalog=${ALLSTACK_PACKAGE_CATALOG:-}
if [ -n "$catalog" ]; then
  if [ ! -f "$catalog" ]; then
    printf '%s\n' '找不到指定的课程数据库。' >&2
    exit 1
  fi
  catalog="$(cd "$(dirname -- "$catalog")" && pwd)/$(basename -- "$catalog")"
fi
case "$api" in
  ''|https://*|http://localhost:*|http://127.0.0.1:*|http://\[::1\]:*) ;;
  *) printf '%s\n' '云端 API 地址应使用 HTTPS。' >&2; exit 1 ;;
esac

mkdir -p "$(dirname -- "$output")"
output_dir=$(CDPATH='' cd -- "$(dirname -- "$output")" && pwd)
output="$output_dir/$(basename -- "$output")"
stage=$(mktemp -d "$output_dir/.allstack-macos.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 1' HUP INT TERM
app="$stage/$(basename -- "$output")"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

cd "$root"
npm --prefix apps/desktop/frontend ci --no-audit --no-fund
npm --prefix apps/desktop/frontend run build
GOOS=darwin GOARCH="$goarch" CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=13.0 \
  CGO_CFLAGS="${CGO_CFLAGS:-} -mmacosx-version-min=13.0" \
  CGO_LDFLAGS="${CGO_LDFLAGS:-} -mmacosx-version-min=13.0" \
  go build -tags "$tags" -buildvcs=false -trimpath -ldflags='-s -w -extldflags=-mmacosx-version-min=13.0' -o "$app/Contents/MacOS/allstack-desktop" ./apps/desktop
test "$(lipo -archs "$app/Contents/MacOS/allstack-desktop")" = "$cpu"
cp deploy/Info-macos.plist "$app/Contents/Info.plist"
version=$(node -p "require('./apps/desktop/frontend/package.json').version")
test "${version%%-*}" = "$(plutil -extract CFBundleShortVersionString raw deploy/Info-macos.plist)"
plutil -insert YihangVersion -string "$version" "$app/Contents/Info.plist"
icons="$stage/AppIcon.iconset"
mkdir "$icons"
for size in 16 32 128 256 512; do
  sips -z "$size" "$size" deploy/brand-mac.png --out "$icons/icon_${size}x${size}.png" >/dev/null
  sips -z "$((size*2))" "$((size*2))" deploy/brand-mac.png --out "$icons/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns -o "$app/Contents/Resources/AppIcon.icns" "$icons"
go run ./apps/catalog-export -db "$catalog" -out "$app/Contents/Resources/catalog.db"
if [ "${ALLSTACK_PACKAGE_TRIAL:-}" = 1 ]; then
  plutil -replace CFBundleIdentifier -string 'cn.allstack.apprentice.trial' "$app/Contents/Info.plist"
  plutil -replace CFBundleDisplayName -string '一行（试用版）' "$app/Contents/Info.plist"
  plutil -replace CFBundleName -string '一行（试用版）' "$app/Contents/Info.plist"
  touch "$app/Contents/Resources/trial"
fi

if [ -n "$api" ]; then
  printf '%s\n' "$api" > "$app/Contents/Resources/api-endpoint"
fi
if [ -n "$components" ]; then
  ditto "$components" "$app/Contents/Resources/test-runner"
  chmod -R go+rX "$app/Contents/Resources/test-runner"
fi
plutil -lint "$app/Contents/Info.plist"
codesign --sign - "$app"
codesign --verify --strict "$app"
mv "$app" "$output"
printf '已生成 %s\n' "$output"
