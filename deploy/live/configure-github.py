#!/usr/bin/python3
"""Enable the site's GitHub OAuth App after checking Device Flow, without binding a user."""
import json
import os
import re
import subprocess
import tempfile
import time
from http.client import HTTPConnection, HTTPSConnection, HTTPException
from pathlib import Path
from urllib.parse import urlencode


CONFIG = Path("/etc/allstack/server.env")


def validate(client_id):
    if not re.fullmatch(r"[A-Za-z0-9]{20}", client_id):
        raise ValueError("请只填写 GitHub OAuth App 的 20 位公开 Client ID。")
    conn = HTTPSConnection("github.com", timeout=10)
    try:
        conn.request("POST", "/login/device/code", urlencode({"client_id": client_id}), {
            "Accept": "application/json",
            "Content-Type": "application/x-www-form-urlencoded",
            "User-Agent": "allstack-apprentice/1",
        })
        response = conn.getresponse()
        data = json.loads(response.read(16384))
        if (response.status != 200 or not isinstance(data, dict)
                or data.get("verification_uri") != "https://github.com/login/device"
                or not data.get("device_code") or not data.get("user_code")
                or not data.get("expires_in") or not data.get("interval")):
            raise ValueError("无法获取 GitHub 设备码。请检查 Client ID 和 Enable Device Flow。")
    finally:
        conn.close()


def write_config(text):
    with tempfile.NamedTemporaryFile("w", dir=CONFIG.parent, delete=False) as target:
        tmp = Path(target.name)
        try:
            target.write(text)
            target.flush()
            os.fsync(target.fileno())
            os.replace(tmp, CONFIG)
        finally:
            tmp.unlink(missing_ok=True)


def restart():
    subprocess.run(["systemctl", "restart", "allstack.service"], check=True)
    for _ in range(20):
        conn = HTTPConnection("127.0.0.1", 8080, timeout=1)
        try:
            conn.request("GET", "/healthz")
            response = conn.getresponse()
            if response.status == 200 and json.loads(response.read())["status"] == "ok":
                return
        except (OSError, HTTPException, ValueError, KeyError):
            pass
        finally:
            conn.close()
        time.sleep(0.4)
    raise RuntimeError("服务健康检查失败。")


def main():
    if os.geteuid() != 0:
        raise SystemExit("请由服务器管理员运行。")
    before = CONFIG.read_text()
    if re.findall(r"^GITHUB_CLIENT_ID=(.*)$", before, re.M) != [""]:
        raise SystemExit("配置已存在或格式异常，未更改。")
    client_id = input("请输入 OAuth App 的公开 Client ID，勿填密钥或个人令牌\n").strip()
    try:
        validate(client_id)
    except (OSError, HTTPException, ValueError) as exc:
        raise SystemExit(f"未修改配置。{exc}") from None
    if before != CONFIG.read_text():
        raise SystemExit("配置在验证期间已变更，请重试。")
    write_config(re.sub(r"^GITHUB_CLIENT_ID=$", "GITHUB_CLIENT_ID=" + client_id, before, flags=re.M))
    try:
        restart()
    except (RuntimeError, OSError, subprocess.CalledProcessError):
        write_config(before)
        restart()
        raise SystemExit("启动失败，已恢复原配置。") from None
    print("GitHub 设备授权已启用，学生可在账号与设置中绑定自己的账号。")


if __name__ == "__main__":
    main()
