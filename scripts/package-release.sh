#!/bin/sh
# Public packages always pin the site in the Go client, even when launched
# with developer overrides or an old profile.
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
version=$(node -p "require('./apps/desktop/frontend/package.json').version")
out=${ALLSTACK_RELEASE_OUTPUT:-"$root/bin/release-v$version"}
mkdir -p "$out"
out=$(cd "$out" && pwd)
export ALLSTACK_OFFICIAL=1 ALLSTACK_TRIAL_OUTPUT="$out" VITE_ALLSTACK_INSTALL_URL="https://s.somecoder.cn/#download"
export ALLSTACK_PACKAGE_CATALOG="${ALLSTACK_PACKAGE_CATALOG:-$root/data/server.db}"
unset ALLSTACK_PACKAGE_TRIAL
# Never silently publish an unsigned build or generate a new trust root.
go run ./apps/release-sign -check
package_windows() {
  ./scripts/package-trial-windows.sh "$@"
  if [ "${1:-}" = --portable ]; then
    go run ./apps/release-sign windows-x64-portable "$version" "$out/一行-v$version-Windows-x64-Portable.exe"
  else
    go run ./apps/release-sign windows-x64 "$version" "$out/一行-v$version-Windows-x64.exe"
  fi
}
package_mac() (
  arch=$1
  test "$(uname -s)" = Darwin || { echo '需要 macOS 打包机。' >&2; exit 1; }
  test "${version%%-*}" = "$(plutil -extract CFBundleShortVersionString raw deploy/Info-macos.plist)"
  image="一行-v$version-macOS-$arch.dmg"
  dest="$out"
  if [ "$arch" = x64 ]; then
    dest="$out/macos-x64"
    components=${ALLSTACK_MAC_X64_COMPONENTS:-"$root/bin/test-runner-mac-x64"}
    if [ ! -e "$components" ]; then ./scripts/bundle-macos-x64.sh "$components"; fi
  else
    components=${ALLSTACK_PACKAGE_COMPONENTS:-"$root/bin/test-runner"}
  fi
  if [ -e "$out/$image" ] || [ -e "$dest/一行.app" ]; then
    echo '目标已存在，请设置 ALLSTACK_RELEASE_OUTPUT。' >&2
    exit 1
  fi
  mkdir -p "$dest"
  stage=$(mktemp -d "$out/.mac.XXXXXX")
  trap 'rm -rf -- "$stage"' EXIT
  trap 'exit 1' HUP INT TERM
  mkdir "$stage/volume"
  ALLSTACK_MAC_ARCH="$arch" ALLSTACK_PACKAGE_OUTPUT="$stage/volume/一行.app" \
    ALLSTACK_PACKAGE_COMPONENTS="$components" ./scripts/package-macos.sh
  ln -s /Applications "$stage/volume/Applications"
  hdiutil create -quiet -srcfolder "$stage/volume" -volname "一行 v$version" -fs HFS+ -format UDZO "$stage/$image"
  hdiutil verify -quiet "$stage/$image"
  mv "$stage/volume/一行.app" "$dest/"
  mv "$stage/$image" "$out/"
  shasum -a 256 "$out/$image"
  go run ./apps/release-sign "macos-$arch" "$version" "$out/$image"
)
case "${1:-all}" in
  windows) package_windows ;;
  portable) package_windows --portable ;;
  macos|macos-arm64) package_mac arm64 ;;
  macos-x64) package_mac x64 ;;
  all)
    package_windows
    package_windows --portable
    package_mac arm64
    package_mac x64
    ;;
  *) echo "用法：$0 [all|windows|portable|macos-arm64|macos-x64]" >&2; exit 1 ;;
esac
