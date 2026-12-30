#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
version=$(node -p "require('./apps/desktop/frontend/package.json').version")
arch=$(uname -m)
app='一行（试用版）.app'
image="一行-v$version-macOS-$arch.dmg"
output=${ALLSTACK_TRIAL_OUTPUT:-"$root/bin"}
mkdir -p "$output"
output=$(cd "$output" && pwd)
if [ -e "$output/$app" ] || [ -e "$output/$image" ]; then
  printf '%s\n' '试用版已存在，请用 ALLSTACK_TRIAL_OUTPUT 指定新的输出目录。' >&2
  exit 1
fi
stage=$(mktemp -d "$output/.trial.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 1' HUP INT TERM
mkdir "$stage/volume"
ALLSTACK_PACKAGE_COMPONENTS="${ALLSTACK_PACKAGE_COMPONENTS:-$root/bin/test-runner}" \
ALLSTACK_PACKAGE_CATALOG="${ALLSTACK_PACKAGE_CATALOG:-$root/data/server.db}" \
ALLSTACK_PACKAGE_TRIAL=1 ALLSTACK_PACKAGE_OUTPUT="$stage/volume/$app" ./scripts/package-macos.sh
ln -s /Applications "$stage/volume/Applications"
cp deploy/trial-macos.txt "$stage/volume/开始学习.txt"
hdiutil create -quiet -srcfolder "$stage/volume" -volname "一行 v$version" -fs HFS+ -format UDZO "$stage/$image"
hdiutil verify -quiet "$stage/$image"
mv "$stage/volume/$app" "$output/$app"
mv "$stage/$image" "$output/$image"
printf '应用已生成 %s\n安装包已生成 %s\n' "$output/$app" "$output/$image"
