#!/bin/sh
# Assemble the Linux first-deployment archive. No private database, developer
# config, storage directory or general repository tree is copied into it.
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
version=$(node -p "require('./apps/desktop/frontend/package.json').version")
name="allstack-v$version-linux-amd64"
out=${ALLSTACK_RELEASE_OUTPUT:-"$root/bin/release-v$version"}
target="$out/$name.tar.gz"
test -d "$out" && test ! -e "$target" || { echo '请先准备桌面版产物，并确认目标部署包尚不存在。' >&2; exit 1; }
stage=$(mktemp -d "$root/bin/.launch-pack.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 1' HUP INT TERM
package="$stage/$name"
mkdir "$package"
export VITE_ALLSTACK_API='' VITE_ALLSTACK_INSTALL_URL='https://s.somecoder.cn/#download'
npm --prefix apps/desktop/frontend run build:student
npm --prefix apps/admin run build
go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$stage/host" ./apps/server
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$package/allstack-server" ./apps/server
python3 scripts/prepare-launch.py "$stage/host" "$out" "$package/data"
mkdir "$package/student-dist" "$package/admin-dist"
cp -R apps/desktop/frontend/student-dist/index.html apps/desktop/frontend/student-dist/assets "$package/student-dist/"
cp -R apps/admin/dist/index.html apps/admin/dist/assets "$package/admin-dist/"
cp deploy/first-install.sh deploy/allstack.service deploy/sqlite-backup.sh deploy/nginx.conf.example deploy/server.env.example "$package/"
cp deploy/LAUNCH.md "$package/README.md"
# Use neutral tar metadata on macOS. Hard-code the single package root.
python3 - "$package" <<'PY'
from pathlib import Path
import hashlib,sys,tarfile
root=Path(sys.argv[1])
def digest(path):
    result=hashlib.sha256()
    with path.open('rb') as f:
        while chunk:=f.read(1<<20):
            result.update(chunk)
    return result.hexdigest()
files=sorted(root.rglob('*'))
with (root/'SHA256SUMS').open('x',encoding='utf-8') as out:
    for p in files:
        if p.is_symlink() or p.name.startswith('.'):
            raise ValueError('请检查打包目录 '+str(p))
        if p.is_file():
            print(digest(p),'',p.relative_to(root),file=out)
def anonymous(info):
    info.uid=info.gid=0
    info.uname=info.gname='root'
    return info
with tarfile.open(str(root)+'.tar.gz','x:gz',compresslevel=1) as archive:
    archive.add(root,arcname=root.name,filter=anonymous)
PY
mv "$package.tar.gz" "$target"
shasum -a 256 "$target"
