"""在学生的 Linux 终端运行。只读检查，不启动或终止服务，不上传任何数据。"""
import http.client
import json
import os
import stat
import sys
from pathlib import Path

BASE = Path.home() / "apprentice"


def measure(running):
    conn = http.client.HTTPConnection("127.0.0.1", 8091, timeout=4)
    try:
        try:
            conn.connect()
        except ConnectionRefusedError:
            if not running:
                return {"listening": False, "code": 0, "status": "stopped"}
            raise SystemExit("8091 端口没有服务。先看 app.log，确认启动成功。")
        if not running:
            raise SystemExit("8091 仍在监听。请确认已经停止练习服务。")
        conn.request("GET", "/api/health")
        response = conn.getresponse()
        if response.status != 200:
            raise SystemExit("健康检查收到 HTTP %d，请核对路径和服务版本。" % response.status)
        data = json.loads(response.read(65537))
        if not isinstance(data, dict) or data.get("status") != "ok":
            raise SystemExit('健康检查应返回含有 "status":"ok" 的 JSON。')
        return {"listening": True, "code": 200, "status": "ok"}
    finally:
        conn.close()


def main():
    if not sys.platform.startswith("linux"):
        raise SystemExit("请在运行后端的 Linux 练习机上执行。")
    version = BASE / "releases/v1/version.txt"
    log = BASE / "logs/app.log"
    for path in [BASE, version.parent.parent, version.parent, version, log.parent, log]:
        if path.is_symlink():
            raise SystemExit("请检查练习目录，不能用符号链接代替文件或目录。")
    mode = version.stat()
    if not version.is_file() or mode.st_uid != os.getuid() or mode.st_mode & 0o600 != 0o600 or not os.access(version, os.R_OK | os.W_OK):
        raise SystemExit("用 ls -l 检查 version.txt。当前用户应为所有者，且能读写文件。")
    if mode.st_size > 32 or version.read_text(encoding="utf-8").splitlines() != ["v1"]:
        raise SystemExit("version.txt 中只写一行 v1。")
    if not log.is_file() or not os.access(log, os.R_OK) or not log.stat().st_size:
        raise SystemExit("检查日志重定向，logs/app.log 应该可读并有内容。")
    size = log.stat().st_size
    observations = [measure(True)]
    input("已确认服务正常。到另一个终端停止后端，再回来按回车。")
    observations.append(measure(False))
    input("已确认端口关闭。重新启动同一服务，等启动完成再按回车。")
    observations.append(measure(True))
    final = log.stat().st_size
    if final <= size:
        raise SystemExit("重启后 app.log 没有增加。请用 >> 追加日志，再试一次。")
    print("只把下一行复制到 linux-check.json，不要复制终端提示。")
    print(json.dumps({"version": "v1", "mode": oct(stat.S_IMODE(mode.st_mode)),
                      "logBytes": [size, final], "health": observations}))


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, EOFError, http.client.HTTPException):
        sys.exit("请检查练习目录、文件权限和健康接口的 JSON，再从头运行检查。")
