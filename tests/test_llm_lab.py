"""Lab ownership and isolation checks; no model or installed app required."""
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("llm_lab", ROOT / "scripts/llm_lab.py")
lab = importlib.util.module_from_spec(spec)
spec.loader.exec_module(lab)


class HeadlessLabIsolation(unittest.TestCase):
    def test_refuses_state_for_another_checkout(self):
        with tempfile.TemporaryDirectory() as directory:
            base = Path(directory)
            (base / "state.json").write_text(json.dumps({"format": 1, "root": directory, "checkout": "/other-checkout"}))
            with self.assertRaises(RuntimeError):
                lab.load_state(base)

    def test_does_not_stop_reused_or_foreign_pid(self):
        with tempfile.TemporaryDirectory() as directory:
            child = subprocess.Popen(["sleep", "30"], start_new_session=True)
            try:
                state = {"root": directory, "processes": [{"pid": child.pid, "stamp": "different process identity"}]}
                lab.stop(state)
                self.assertIsNone(child.poll())
                self.assertFalse(json.loads((Path(directory) / "state.json").read_text())["running"])
            finally:
                child.terminate()
                child.wait(timeout=5)

    def test_does_not_inherit_installed_preconfiguration_or_database(self):
        with patch.dict(os.environ, {"APP_CONFIG_FILE": "/installed/private-config", "APP_CONFIG_DEFAULT_FILE": "/installed/default-config", "DATABASE_URL": "postgres://production", "TEST_DATABASE_URL": "postgres://production", "LIVE_SECRETARY_DATA_DIR": "/installed/data"}):
            with patch.object(lab, "executable", return_value="/usr/bin/true"):
                env = lab.tool_env()
        for key in ("APP_CONFIG_FILE", "APP_CONFIG_DEFAULT_FILE", "DATABASE_URL", "TEST_DATABASE_URL", "LIVE_SECRETARY_DATA_DIR"):
            self.assertNotIn(key, env)

    def test_private_profile_cannot_be_in_repository(self):
        with self.assertRaises(RuntimeError):
            lab.profile(ROOT / "dist/private-model.json")

    def test_debug_capture_stops_without_waiting_for_next_heartbeat(self):
        released = threading.Event()
        class Handler(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"
            def log_message(self, *args):
                pass
            def do_GET(self):
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.send_header("Transfer-Encoding", "chunked")
                self.end_headers()
                data = b'data: {"type":"connected"}\n\n'
                self.wfile.write(f"{len(data):x}\r\n".encode() + data + b"\r\n")
                self.wfile.flush()
                released.wait(5)
                self.close_connection = True
        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            with tempfile.TemporaryDirectory() as directory:
                path = Path(directory) / "debug.sse"
                start = time.monotonic()
                with lab.debug_capture({"url": f"http://127.0.0.1:{server.server_port}"}, path):
                    for _ in range(100):
                        if path.exists() and b"connected" in path.read_bytes():
                            break
                        time.sleep(.01)
                self.assertLess(time.monotonic() - start, 2)
                self.assertIn(b"connected", path.read_bytes())
        finally:
            released.set()
            server.shutdown()
            server.server_close()
            thread.join(timeout=2)


if __name__ == "__main__":
    unittest.main()
