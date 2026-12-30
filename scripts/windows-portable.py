"""Package the Windows runner and verify the resources embedded by Go."""
import hashlib
import json
import mmap
from pathlib import Path
import re
import shutil
import struct
import sys
import zipfile


def check_exe(path, gui=False):
    with path.open("rb") as stream:
        header = stream.read(4096)
    pe = struct.unpack_from("<I", header, 60)[0]
    if (header[:2] != b"MZ" or header[pe:pe + 6] != b"PE\0\0\x64\x86"
            or struct.unpack_from("<H", header, pe + 24)[0] != 0x20B
            or gui and struct.unpack_from("<H", header, pe + 24 + 68)[0] != 2):
        raise ValueError(f"Windows x64 程序格式错误 {path}")


def prepare(client, runner):
    core = runner / "node_modules/playwright-core"
    browsers = json.loads((core / "browsers.json").read_text("utf-8"))["browsers"]
    check_exe(runner / "node.exe")
    for name, program in (("chromium-headless-shell", "chrome-headless-shell-win64/chrome-headless-shell.exe"),
                          ("ffmpeg", "ffmpeg-win64.exe")):
        revision = next(b["revision"] for b in browsers if b["name"] == name)
        check_exe(core / ".local-browsers" / (name.replace("-", "_") + "-" + revision) / program)

    archive = client / "runner.zip"
    seen = set()
    with zipfile.ZipFile(archive, "x") as package:
        if runner.is_symlink():
            raise ValueError(f"组件目录不能是软链接 {runner}")
        for path in sorted(runner.rglob("*")):
            name = path.relative_to(runner).as_posix()
            if path.is_symlink() or re.search(r'[\x00-\x1f<>:"\\|?*]', name) or name.casefold() in seen:
                raise ValueError(f"无效的 Windows 组件路径 {name}")
            seen.add(name.casefold())
            if path.is_dir():
                continue
            if not path.is_file():
                raise ValueError(f"需要普通文件 {name}")
            # Fixed timestamps keep the cache key stable across rebuilds.
            info = zipfile.ZipInfo(name)
            info.compress_type = zipfile.ZIP_DEFLATED
            with path.open("rb") as src, package.open(info, "w") as dst:
                shutil.copyfileobj(src, dst)
    with archive.open("rb") as stream, mmap.mmap(stream.fileno(), 0, access=mmap.ACCESS_READ) as data:
        (client / "runner-id").write_text(hashlib.sha256(data).hexdigest(), "ascii")


def verify(client, exe):
    check_exe(exe, gui=True)
    with zipfile.ZipFile(client / "runner.zip") as package:
        damaged = package.testzip()
        if damaged is not None:
            raise ValueError(f"网页组件损坏 {damaged}")
        count = len(package.namelist())
    with exe.open("rb") as stream, mmap.mmap(stream.fileno(), 0, access=mmap.ACCESS_READ) as image:
        for name in ("catalog.db", "runner.zip", "runner-id"):
            with (client / name).open("rb") as src, mmap.mmap(src.fileno(), 0, access=mmap.ACCESS_READ) as data:
                if image.find(data) < 0:
                    raise ValueError(f"EXE 内置资源与原文件不一致 {name}")
    print(f"已核对 Windows x64 图形程序、内置课程数据库和 {count} 个网页验收组件文件。")


action, stage = sys.argv[1], Path(sys.argv[2])
if action == "prepare":
    prepare(stage / "client", Path(sys.argv[3]))
elif action == "verify":
    verify(stage / "client", stage / "trial.exe")
else:
    raise ValueError("请选择 prepare 或 verify")
