#!/usr/bin/env python3
"""Publish only the four signed installers, signatures and checksums using local gh auth."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
REPO = "zuozhiwei/yihang-releases"
PACKAGES = {
    "windows-x64": "Windows-x64.exe",
    "windows-x64-portable": "Windows-x64-Portable.exe",
    "macos-arm64": "macOS-arm64.dmg",
    "macos-x64": "macOS-x64.dmg",
}


def gh(*args):
    return subprocess.check_output(["gh", *args], text=True, cwd=ROOT, env={
        **os.environ, "GH_REPO": REPO, "GH_HOST": "github.com", "GH_PROMPT_DISABLED": "1"
    }).strip()


def publish(version, notes, directory, stage):
    if not re.fullmatch(r'[0-9]+\.[0-9]+\.[0-9]+(-beta\.[1-9][0-9]*)?', version):
        raise SystemExit("请检查日期版本号。")
    if not notes or len(notes) > 2000 or "\0" in notes:
        raise SystemExit("需要填写公开更新说明，最多 2000 字。")
    tag = "v" + version
    beta = "-beta." in version
    checks = []
    for platform, suffix in PACKAGES.items():
        dest = stage / f"YiHang-{tag}-{suffix}"
        for extra in ("", ".sig"):
            f = directory / f"一行-{tag}-{suffix}{extra}"
            if f.is_symlink() or not f.is_file() or extra and f.stat().st_size > 89:
                raise SystemExit(f"请检查文件 {f.name}")
            shutil.copyfile(f, stage / (dest.name + extra))
        line = subprocess.check_output(["go", "run", "./apps/release-sign", "-verify",
                                        platform, version, dest], text=True, cwd=ROOT).strip()
        if not line.endswith("  " + dest.name):
            raise SystemExit("请检查发布文件名。")
        checks.append(line)
    (stage / "SHA256SUMS").write_text("\n".join(checks) + "\n")
    expected = {}
    for file in stage.iterdir():
        with file.open("rb") as stream:
            sha = hashlib.sha256()
            for chunk in iter(lambda: stream.read(1024 * 1024), b""):
                sha.update(chunk)
            digest = sha.hexdigest()
        expected[file.name] = ("sha256:" + digest, file.stat().st_size, "uploaded")

    # Only resume a matching draft. Never overwrite assets or edit an existing release.
    previous = json.loads(gh("api", f"repos/{REPO}/releases?per_page=100"))
    draft = next((r for r in previous if r["tag_name"] == tag), None)
    if not draft:
        gh("release", "create", tag, "--draft", "--title", "一行 " + tag,
           "--notes", notes, "--prerelease=" + str(beta).lower())
    rid = gh("release", "view", tag, "--json", "databaseId", "--jq", ".databaseId")
    def inspect():
        r = json.loads(gh("api", f"repos/{REPO}/releases/{rid}"))
        if (not r["draft"] or r["tag_name"] != tag or r["prerelease"] != beta or
                r["body"].strip().replace("\r\n", "\n") != notes):
            raise SystemExit("版本已发布或草稿信息不匹配，未覆盖。")
        found = set()
        for asset in r["assets"]:
            name = asset["name"]
            if (asset.get("digest"), asset["size"], asset["state"]) != expected.get(name):
                raise SystemExit(f"草稿中发现异常文件，请核对 {name}")
            found.add(name)
        return sorted(set(expected) - found)

    pending = inspect()
    if pending:
        print("正在上传", tag, *pending, flush=True)
        gh("release", "upload", tag, *(str(stage / name) for name in pending))
    if inspect():
        raise SystemExit("上传尚未完成。可用同一命令重试。")
    gh("release", "edit", tag, "--draft=false", "--latest=" + str(not beta).lower())
    print(f"https://github.com/{REPO}/releases/tag/{tag}")
    print(f"请在管理后台的「安装包」中导入 {tag}，核对后发布到首页。")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    current = json.loads((ROOT / "apps/desktop/frontend/package.json").read_text())["version"]
    parser.add_argument("--version", default=current, help="默认使用桌面端当前版本")
    parser.add_argument("--build", action="store_true", help="先打包当前版本，重试上传时请省略")
    parser.add_argument("--notes-file", required=True, type=Path)
    args = parser.parse_args()
    folder = Path(os.environ.get("ALLSTACK_RELEASE_OUTPUT", ROOT / "bin" / ("release-v" + args.version)))
    notes = args.notes_file.read_text().strip()
    if args.build:
        if args.version != current:
            parser.error("只能打包当前版本。上传已有版本时请去掉 --build。")
        gh("api", f"repos/{REPO}")
        env = {**os.environ, "ALLSTACK_RELEASE_OUTPUT": str(folder.resolve())}
        subprocess.run([ROOT / "scripts/package-release.sh", "all"], cwd=ROOT, env=env, check=True)
    with tempfile.TemporaryDirectory(prefix="yihang-release-") as temp:
        publish(args.version, notes, folder, Path(temp))
