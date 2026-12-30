#!/bin/sh
set -eu
umask 077

source=${1:?用法：sqlite-backup.sh <绝对路径的数据库> <备份目录>}
destination=${2:?用法：sqlite-backup.sh <绝对路径的数据库> <备份目录>}
case "$source" in
  /*) ;;
  *) printf '%s\n' '数据库必须使用绝对路径。' >&2; exit 1 ;;
esac
if [ ! -f "$source" ]; then
  printf '%s\n' '没有找到源数据库。' >&2
  exit 1
fi
mkdir -p -- "$destination"
cd -- "$destination"
temporary=$(mktemp './.server-XXXXXX')
trap 'rm -f -- "$temporary"' EXIT
trap 'exit 1' HUP INT TERM
sqlite3 -batch -readonly "$source" '.timeout 10000' ".backup '$temporary'"
if [ "$(sqlite3 -batch -readonly "file:$temporary?immutable=1" 'PRAGMA integrity_check;')" != 'ok' ]; then
  printf '%s\n' '备份一致性检查失败。' >&2
  exit 1
fi
archive="server-$(date -u +%Y%m%dT%H%M%SZ)-$$.db"
mv -- "$temporary" "$archive"
printf '已备份 %s/%s\n' "$(pwd)" "$archive"
