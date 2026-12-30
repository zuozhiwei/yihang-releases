#!/bin/sh
# Build on macOS or Linux with Go, Node and go-winres. The installer needs
# 7-Zip and NSIS 3, while --portable uses Python 3.
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
version=$(node -p "require('./apps/desktop/frontend/package.json').version")
case "$version" in
  *-beta.*) numeric_version="${version%%-*}.${version##*.}" ;;
  *) numeric_version="$version.65535" ;;
esac
out=${ALLSTACK_TRIAL_OUTPUT:-"$root/bin"}
runner=${ALLSTACK_PACKAGE_COMPONENTS:-"$root/bin/test-runner-win-x64"}
source_db=${ALLSTACK_PACKAGE_CATALOG:-"$root/data/server.db"}
api=${ALLSTACK_PACKAGE_API:-}
client_name=AllstackTrial.exe
manifest="$root/deploy/winres-trial.json"
guide=deploy/trial-windows.txt
build_tags=production
variant=-DTRIAL
if [ "${ALLSTACK_OFFICIAL:-}" = 1 ]; then
  api=
  client_name=AllstackDesktop.exe
  manifest="$root/deploy/winres.json"
  guide=deploy/windows.txt
  build_tags=production,official
  variant=-DOFFICIAL
fi
sevenzip=${SEVENZIP:-7zz}
name="一行-v$version-Windows-x64"
case "$#:${1:-}" in
  0:) portable=no; name="$name.exe"; set -- go-winres makensis "$sevenzip" ;;
  1:--portable) portable=yes; name="$name-Portable.exe"; set -- go-winres python3 ;;
  *) echo "用法：$0 [--portable]" >&2; exit 1 ;;
esac
mkdir -p "$out" "$root/bin"
if [ -e "$out/$name" ] || [ -L "$out/$name" ]; then
  echo '目标文件已存在，请用 ALLSTACK_TRIAL_OUTPUT 选择新目录。' >&2
  exit 1
fi
case "$api" in
  ''|https://*|http://localhost:*|http://127.0.0.1:*|http://\[::1\]:*) ;;
  *) echo '请使用 HTTPS 服务器地址。' >&2; exit 1 ;;
esac
for tool in "$@"; do
  command -v "$tool" >/dev/null || { echo "缺少构建工具 $tool" >&2;exit 1; }
done
stage=$(mktemp -d "$root/bin/.win-trial.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 1' HUP INT TERM
if [ ! -e "$runner" ]; then
  ./scripts/bundle-windows-runner.sh "$runner"
fi
test -f "$runner/node.exe" && test -f "$runner/dist/runner.js" && test -d "$runner/node_modules/playwright-core/.local-browsers" || {
  echo '缺少 Windows 网页验收组件。' >&2; exit 1;
}
npm --prefix apps/desktop/frontend ci --no-audit --no-fund
npm --prefix apps/desktop/frontend run build
mkdir -p "$stage/client/frontend"
cp apps/desktop/*.go "$stage/client/"
cp -R apps/desktop/frontend/dist apps/desktop/frontend/package.json "$stage/client/frontend/"
go-winres make --in "$manifest" --out "$stage/client/trial" --arch amd64 --file-version "$numeric_version" --product-version "$numeric_version"
if [ "$portable" = yes ]; then
  resources="$stage/client"
  tags="$build_tags,portable"
  client="$stage/trial.exe"
  printf '%s' "$api" > "$resources/api-endpoint"
  python3 scripts/windows-portable.py prepare "$stage" "$runner"
else
  payload="$stage/payload"
  resources="$payload/Resources"
  tags="$build_tags"
  client="$payload/App/$client_name"
  mkdir -p "$payload/App" "$resources"
fi
go run ./apps/catalog-export -db "$source_db" -out "$resources/catalog.db"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -tags "$tags" \
  -ldflags='-s -w -H windowsgui' -o "$client" "$stage/client"
if [ "$portable" = yes ]; then
  python3 scripts/windows-portable.py verify "$stage"
  mv "$client" "$out/$name"
  shasum -a 256 "$out/$name"
  exit 0
fi

# Pin the official Microsoft x64 offline installer in this release. Check the
# Microsoft signature and refresh URL and digest together for a newer runtime.
webview=${ALLSTACK_WEBVIEW2_INSTALLER:-}
if [ -z "$webview" ]; then
  webview="$stage/WebView2.exe"
  curl -fsSL --proto '=https' --proto-redir '=https' --retry 3 --connect-timeout 20 \
    'https://msedge.sf.dl.delivery.mp.microsoft.com/filestreamingservice/files/dce095bb-66f3-4fd6-b0f0-fe4592ee7bc4/MicrosoftEdgeWebView2RuntimeInstallerX64.exe' -o "$webview"
fi
webview="$(cd "$(dirname -- "$webview")" && pwd)/$(basename -- "$webview")"
printf '%s  %s\n' '3676000d661ef2532b384d985c4e508862f3f7c0426a9e7c66895c28d9f0c8ac' "$webview" | shasum -a 256 -c -

go-winres extract --dir "$stage/icons" "$client"
cp "$stage/icons/#1_0000.ico" "$stage/trial.ico"
if [ "$variant" = -DTRIAL ]; then touch "$payload/Resources/trial"; fi
if [ -n "$api" ]; then printf '%s\n' "$api" > "$payload/Resources/api-endpoint"; fi
cp -R "$runner" "$payload/Resources/test-runner"
cp "$guide" "$payload/开始学习.txt"
node scripts/windows-payload.mjs "$stage" prepare
makensis -V3 -INPUTCHARSET UTF8 "$variant" "-DSTAGE=$stage" "-DVERSION=$version" "-DNUMERIC_VERSION=$numeric_version" "-DWEBVIEW=$webview" deploy/trial-windows.nsi
"$sevenzip" t "$stage/trial.exe"
"$sevenzip" x -y -bso0 -bsp0 "-o$stage/check" "$stage/trial.exe"
node scripts/windows-payload.mjs "$stage" verify "$webview"
mv "$stage/trial.exe" "$out/$name"
shasum -a 256 "$out/$name"
