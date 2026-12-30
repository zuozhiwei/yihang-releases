#!/usr/bin/env python3
"""Build the initial server.db and releases/ from an official desktop release.

Usage: python3 scripts/prepare-launch.py SERVER RELEASE_DIRECTORY NEW_DATA_DIRECTORY
Use only for a new deployment. Never reads the development server's database.
"""
import argparse
from contextlib import closing
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import sqlite3
import subprocess
import tempfile
import time


def initialize(server, work, database):
    """Run the real migrations with an isolated environment and no administrator."""
    env = {
        "HOME": str(work), "TMPDIR": str(work), "PATH": os.defpath,
        "APP_ADDR": "127.0.0.1:0", "APP_DB": str(database),
        "APP_RELEASE_DIR": str(work / "unused-releases"),
    }
    log = work / "startup.log"
    with log.open("wb") as output, subprocess.Popen(
        [str(server)], cwd=work, env=env, stdin=subprocess.DEVNULL,
        stdout=output, stderr=subprocess.STDOUT,
    ) as proc:
        try:
            deadline = time.monotonic() + 30
            while proc.poll() is None and time.monotonic() < deadline:
                if "正在监听 127.0.0.1:" in log.read_text(errors="replace"):
                    break
                time.sleep(0.05)
            else:
                raise RuntimeError("初始化服务失败\n" + log.read_text(errors="replace"))
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=12)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    raise RuntimeError("初始化服务未能正常退出")
        if proc.returncode != 0:
            raise RuntimeError("初始化服务退出异常\n" + log.read_text(errors="replace"))


def encode(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"), allow_nan=False)


def restore_catalog(db, catalog):
    """Rebuild only the current publication, including its versioned grading snapshots."""
    if catalog.execute("PRAGMA user_version").fetchone() != (2,):
        raise ValueError("不支持的桌面课程库格式")
    version, preview = catalog.execute(
        "SELECT version,has_preview FROM content_cache_state WHERE singleton=1"
    ).fetchone()
    if version <= 0 or preview:
        raise ValueError("请使用已发布的课程库")
    keys = {(uid, rev): json.loads(raw) for uid, rev, raw in catalog.execute(
        "SELECT task_id,task_version,quiz FROM offline_quiz")}
    rows = catalog.execute(
        "SELECT kind,id,payload FROM content_cache_records ORDER BY kind,json_extract(payload,'$.order'),id"
    ).fetchall()
    tutorials = {}
    # The server seeds its own initial curriculum on first boot. At this point the
    # database is brand new. Replace that seed with one complete published baseline.
    for table in ("content_work_history", "content_records", "content_releases"):
        db.execute("DELETE FROM " + table)
    questions = 0
    for kind, uid, raw in rows:
        item = json.loads(raw)
        if item["id"] != uid:
            raise ValueError("课程编号与记录不一致")
        if kind == "courses":
            # Courses sort before tasks. Keep the exact fields in content.TutorialSnapshot.
            tutorials.setdefault(item["taskId"], []).append({
                k: item[k] for k in ("id", "title", "summary", "markdown", "videos", "resources") if k in item
            })
        if kind == "tasks" and item["kind"] == "micro":
            answers = keys.pop((uid, item["taskVersion"]), None)
            if not answers or len(answers) != len(item["quiz"]):
                raise ValueError(f"练习 {uid} 判题信息不完整")
            for question, key in zip(item["quiz"], answers):
                if not all(key.get(k) for k in ("answers", "hint", "explanation")):
                    raise ValueError(f"练习 {uid} 缺少答案或解析")
                question.update({k: key[k] for k in ("answers", "hint", "explanation")})
                questions += 1
            raw = encode(item)
        db.execute("INSERT INTO content_records(kind,id,payload,published_version) VALUES(?,?,?,?)",
                   (kind, uid, raw, version))
        if kind in ("tasks", "projects"):
            if kind == "tasks" and uid in tutorials:
                item["tutorials"] = tutorials.pop(uid)
            db.execute("""INSERT INTO content_work_history
                (id,task_version,rule_version,rubric_version,published_version,payload)
                VALUES(?,?,?,?,?,?)""", (uid, item["taskVersion"], item["ruleVersion"],
                                         item["rubricVersion"], version, encode(item)))
    if keys or tutorials or not rows:
        raise ValueError("发布内容与教程或判题信息未能一一对应")
    db.execute("INSERT INTO content_releases(version,changed_records) VALUES(?,?)", (version, len(rows)))
    db.execute("UPDATE content_server_state SET version=? WHERE singleton=1", (version,))
    print(f"已还原课程 v{version}，共 {len(rows)} 条发布记录、{questions} 道即时练习。")


def add_packages(db, source, destination):
    installers = list(source.glob("一行-v*-Windows-x64.exe"))
    match = len(installers) == 1 and re.fullmatch(
        r"一行-v([0-9]+\.[0-9]+\.[0-9]+(?:-beta\.[1-9][0-9]*)?)-Windows-x64\.exe", installers[0].name)
    if not match:
        raise ValueError("请选择只含一个发布版本的发布目录")
    version = match.group(1)
    destination.mkdir(mode=0o700)
    for platform, suffix in (
        ("windows-x64", "Windows-x64.exe"),
        ("windows-x64-portable", "Windows-x64-Portable.exe"),
        ("macos-arm64", "macOS-arm64.dmg"),
        ("macos-x64", "macOS-x64.dmg"),
    ):
        package = source / f"一行-v{version}-{suffix}"
        if package.is_symlink() or not package.is_file() or not 0 < package.stat().st_size <= 1 << 30:
            raise ValueError(f"安装包不存在或大小无效 {package.name}")
        uid = secrets.token_hex(16)
        digest = hashlib.sha256()
        target = destination / (uid + ".bin")
        with package.open("rb") as src, target.open("xb") as dst:
            while chunk := src.read(1024 * 1024):
                dst.write(chunk)
                digest.update(chunk)
            size = dst.tell()
        target.chmod(0o600)
        if size != package.stat().st_size:
            raise ValueError(f"复制期间安装包大小发生变化 {package.name}")
        signature = package.with_name(package.name + ".sig").read_text(encoding="ascii").strip()
        db.execute("""INSERT INTO desktop_releases
            (id,platform,version,filename,size,sha256,notes,published,signature) VALUES(?,?,?,?,?,?,'',1,?)""",
            (uid, platform, version, package.name, size, digest.hexdigest(), signature))
        print(f"{digest.hexdigest()}  {package.name}")


def prepare(server, source, output):
    if os.path.lexists(output):
        raise FileExistsError(f"输出目录已存在，不会覆盖任何数据 {output}")
    catalog = source / "一行.app/Contents/Resources/catalog.db"
    if not catalog.is_file():
        raise FileNotFoundError(catalog)
    output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".launch-", dir=output.parent) as temp:
        work = Path(temp)
        database = work / "server.db"
        initialize(server, work, database)
        with closing(sqlite3.connect(database.as_uri() + "?mode=rw", uri=True)) as db:
            db.execute("PRAGMA journal_mode=DELETE")
            db.execute("PRAGMA foreign_keys=ON")
            with closing(sqlite3.connect(catalog.as_uri() + "?mode=ro&immutable=1", uri=True)) as src, db:
                restore_catalog(db, src)
                add_packages(db, source, work / "releases")
            allowed = {"platform_migrations", "content_server_migrations", "content_server_state",
                       "content_records", "content_work_history", "content_releases", "desktop_releases"}
            for (name,) in db.execute("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'"):
                if name not in allowed and db.execute(f'SELECT 1 FROM "{name}" LIMIT 1').fetchone():
                    raise ValueError(f"首发库包含意外记录，已停止打包 {name}")
            db.execute("VACUUM")
            if db.execute("PRAGMA integrity_check").fetchall() != [("ok",)] or db.execute("PRAGMA foreign_key_check").fetchone():
                raise ValueError("首发库完整性检查失败")
        output.mkdir(mode=0o700)  # Refuse a competing process even after a long copy.
        database.rename(output / "server.db")
        (work / "releases").rename(output / "releases")
    print(f"仅用于首次部署，已生成无账号的初始数据目录 {output}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="从已发布的桌面版生成仅供首次部署的服务端数据目录。")
    parser.add_argument("server", type=Path)
    parser.add_argument("release", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    prepare(args.server.resolve(strict=True), args.release.resolve(strict=True), args.output.absolute())
