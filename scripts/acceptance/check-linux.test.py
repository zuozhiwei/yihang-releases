"""Run with python3 -IB scripts/acceptance/check-linux.test.py in Linux.

Use only a temporary home and an OS-assigned test port. Never touch a
student's service, deployment files or actual logs.
"""
import contextlib
import http.client
from http.server import BaseHTTPRequestHandler, HTTPServer
import importlib.util
import io
import json
from pathlib import Path
import sys
import tempfile
import threading
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location("check_linux", Path(__file__).with_name("check-linux.py"))
script = importlib.util.module_from_spec(spec)
spec.loader.exec_module(script)


@unittest.skipUnless(sys.platform.startswith("linux"), "requires Linux file permissions")
class LinuxChecks(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name) / "apprentice"
        self.version = root / "releases/v1/version.txt"
        self.log = root / "logs/app.log"
        for path in (self.version, self.log):
            path.parent.mkdir(parents=True)
        self.version.write_text("v1\n", encoding="utf-8")
        self.version.chmod(0o640)
        self.log.write_bytes(b"start\n")
        self.enterContext(patch.object(script, "BASE", root))
        self.enterContext(patch("builtins.input", self.answer))
        self.port, self.server = 0, None
        self.requests, self.enters = [], 0
        self.restart = self.append_log = self.stop_first = True
        self.code, self.body = 200, b'{"status":"ok"}'
        self.addCleanup(self.stop)
        self.start()
        connect = http.client.HTTPConnection

        def isolated(host, port, timeout):
            self.assertEqual((host, port), ("127.0.0.1", 8091))
            return connect("127.0.0.1", self.port, timeout=timeout)
        self.enterContext(patch.object(script.http.client, "HTTPConnection", isolated))

    def start(self):
        fixture = self

        class Health(BaseHTTPRequestHandler):
            def do_GET(self):
                fixture.requests.append(self.path)
                self.send_response(fixture.code)
                self.end_headers()
                self.wfile.write(fixture.body)

            def log_message(self, *args):
                pass

        self.server = HTTPServer(("127.0.0.1", self.port), Health)
        self.port = self.server.server_port
        self.assertNotEqual(self.port, 8091)
        self.thread = threading.Thread(target=self.server.serve_forever, args=(0.01,), daemon=True)
        self.thread.start()

    def stop(self):
        if self.server is not None:
            self.server.shutdown()
            self.server.server_close()
            self.thread.join()
            self.server = None

    def answer(self, prompt):
        self.enters += 1
        if self.enters == 1:
            if self.stop_first:
                self.stop()
        else:
            self.assertEqual(self.enters, 2)
            if self.restart:
                self.start()
            if self.append_log:
                with self.log.open("ab") as log:
                    log.write(b"restart\n")
        return ""

    def check(self):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            script.main()
        return json.loads(out.getvalue().splitlines()[-1])

    def test_report(self):
        self.assertEqual(self.check(), {
            "version": "v1", "mode": "0o640", "logBytes": [6, 14],
            "health": [
                {"listening": True, "code": 200, "status": "ok"},
                {"listening": False, "code": 0, "status": "stopped"},
                {"listening": True, "code": 200, "status": "ok"},
            ],
        })
        self.assertEqual(self.requests, ["/api/health", "/api/health"])

    def test_bad_mode(self):
        self.version.chmod(0o400)
        with self.assertRaisesRegex(SystemExit, "读写"):
            self.check()

    def test_wrong_version(self):
        self.version.write_text("v1\nv2\n", encoding="utf-8")
        with self.assertRaisesRegex(SystemExit, "一行"):
            self.check()

    def test_symlink(self):
        self.version.symlink_to(self.version.rename(self.version.with_name("actual.txt")))
        with self.assertRaisesRegex(SystemExit, "符号链接"):
            self.check()

    def test_wrong_health_status(self):
        self.body = b'{"status":"offline"}'
        with self.assertRaisesRegex(SystemExit, "JSON"):
            self.check()

    def test_unavailable(self):
        self.code = 503
        with self.assertRaisesRegex(SystemExit, "503"):
            self.check()

    def test_not_stopped(self):
        self.stop_first = False
        with self.assertRaisesRegex(SystemExit, "仍在监听"):
            self.check()

    def test_restart_failed(self):
        self.restart = False
        with self.assertRaisesRegex(SystemExit, "没有服务"):
            self.check()

    def test_log_did_not_grow(self):
        self.append_log = False
        with self.assertRaisesRegex(SystemExit, "没有增加"):
            self.check()


if __name__ == "__main__":
    unittest.main()
