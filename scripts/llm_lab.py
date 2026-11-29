#!/usr/bin/env python3
"""Isolated source-tree LLM lab. See docs/development/llm-headless-lab.md."""
from __future__ import annotations

import argparse
import contextlib
import datetime as dt
import fcntl
import http.client
import json
import os
from pathlib import Path
import secrets
import shutil
import signal
import socket
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
DEFAULT_PROFILE = Path.home() / ".config/ai-secretary-llm-lab/model.json"


def private_json(path, value):
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    temp = path.with_suffix(".tmp")
    with os.fdopen(os.open(temp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as out:
        json.dump(value, out, ensure_ascii=False, indent=2)
        out.write("\n")
    temp.replace(path)


def profile(path):
    path = path.expanduser().resolve()
    if path.is_relative_to(ROOT):
        raise RuntimeError("Keep the private model profile outside the repository")
    if path.stat().st_mode & 0o077 or path.stat().st_size > 1 << 20:
        raise RuntimeError("Model profile requires chmod 600 and size <= 1 MiB")
    value = json.loads(path.read_text())
    if not all(value.get(k) for k in ("provider", "base_url", "model")):
        raise RuntimeError("Profile requires provider, base_url and model")
    return value


def executable(name, variable, candidates=()):
    selected = os.environ.get(variable)
    for candidate in ([selected] if selected else []) + list(candidates) + [shutil.which(name)]:
        if candidate and Path(candidate).is_file() and os.access(candidate, os.X_OK):
            return str(Path(candidate).resolve())
    raise RuntimeError(f"Cannot find {name}; set {variable}")


def tool_env():
    env = dict(os.environ)
    go = executable("go", "LLM_LAB_GO", [ROOT / "dist/macos/toolchain/go/bin/go"])
    nodes = sorted((ROOT / "dist/macos/toolchain").glob("node-v*/bin/node"), reverse=True)
    node = executable("node", "LLM_LAB_NODE", nodes)
    env["PATH"] = os.pathsep.join([str(Path(go).parent), str(Path(node).parent), env.get("PATH", "")])
    env["SECRETARY_PLUGIN_NODE"] = node
    # No inherited production database, local-model daemon, or preconfiguration.
    for key in ("DATABASE_URL", "TEST_DATABASE_URL", "LIVE_SECRETARY_DATA_DIR", "APP_CONFIG_FILE", "APP_CONFIG_DEFAULT_FILE", "LOCAL_LLM_URL"):
        env.pop(key, None)
    electron = ROOT / "platforms/macos/node_modules/electron/dist/Electron.app/Contents/MacOS/Electron"
    if not electron.exists():
        electron = ROOT / "platforms/macos/node_modules/electron/dist/electron"
    if electron.exists() and "SECRETARY_EDITOR_RUNTIME" not in env:
        env["SECRETARY_EDITOR_RUNTIME"] = str(electron)
        env["SECRETARY_EDITOR_RUNTIME_ENTRY"] = str(ROOT / "platforms/macos/editor-worker.cjs")
    env.pop("ELECTRON_RUN_AS_NODE", None)
    return env


def pg_bin():
    pgctl = executable("pg_ctl", "LLM_LAB_PG_CTL", [ROOT / "dist/macos/toolchain/postgres-test-17/bin/pg_ctl", "/opt/homebrew/opt/postgresql@17/bin/pg_ctl", "/usr/lib/postgresql/17/bin/pg_ctl"])
    return Path(pgctl).parent


def port():
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def run(command, env, *, cwd=ROOT, log=None):
    result = subprocess.run(list(map(str, command)), env=env, cwd=cwd, stdout=log, stderr=subprocess.STDOUT if log else None)
    if result.returncode:
        raise RuntimeError(f"{Path(command[0]).name} failed ({result.returncode}); see lab logs")


def api(state, method, path, body=None, *, raw=None, filename=None):
    headers = {"Content-Type": "application/json"}
    data = json.dumps(body).encode() if body is not None else None
    if raw is not None:
        data = raw
        headers = {"Content-Type": "application/octet-stream", "X-Plugin-Filename": filename}
    request = urllib.request.Request(state["url"] + path, data=data, method=method, headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            content = response.read()
            return json.loads(content) if content else None
    except urllib.error.HTTPError as error:
        # Never echo request bodies, headers, model credentials, or DSNs.
        raise RuntimeError(f"Lab API {method} {path}: HTTP {error.code}") from None


def wait_ready(url, processes=(), timeout=60):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if any(process.poll() is not None for process in processes):
            raise RuntimeError("Lab process exited; see lab logs")
        try:
            with urllib.request.urlopen(url, timeout=1) as response:
                if response.status == 200:
                    return
        except (OSError, urllib.error.URLError):
            pass
        time.sleep(0.2)
    raise RuntimeError("Lab readiness timed out; see lab logs")


def pg_env(state):
    return {**tool_env(), "PGHOST": "127.0.0.1", "PGPORT": str(state["pg_port"]), "PGUSER": "llm_lab", "PGPASSWORD": Path(state["password_file"]).read_text().strip()}


def runtime_env(state):
    env = pg_env(state)
    base = Path(state["root"])
    env.update(DATABASE_URL=f"postgres://llm_lab@127.0.0.1:{state['pg_port']}/llm_lab?sslmode=disable", DATABASE_PASSWORD_FILE=state["password_file"], APP_MASTER_KEY_FILE=str(base / "secrets/master-key"), DATA_DIR=str(base / "data"), LOCAL_WEB_ONLY="true", LISTEN_ADDR=state["url"].removeprefix("http://"), PUBLIC_URL=state["url"], WEB_DIR=str(ROOT / "platforms/web/public"), DOCUMENT_PARSER_URL=state["parser_url"], LIVE_LLM_CONFIG_FILE=state["profile"], LIVE_DOCUMENT_PARSER=str(base / "bin/document-parser"))
    # Tests get a different database; each test additionally creates its own schema.
    env["TEST_DATABASE_URL"] = f"postgres://llm_lab:{urllib.parse.quote(env['PGPASSWORD'], safe='')}@127.0.0.1:{state['pg_port']}/llm_lab_tests?sslmode=disable"
    return env


def process_stamp(pid):
    return subprocess.run(["ps", "-p", str(pid), "-o", "lstart=", "-o", "args="], capture_output=True, text=True).stdout.strip()


def launch(state, command, env, name):
    with open(Path(state["root"]) / "logs" / (name + ".log"), "ab", buffering=0) as log:
        process = subprocess.Popen(list(map(str, command)), cwd=ROOT, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=log, start_new_session=True)
    state["processes"].append({"pid": process.pid, "stamp": process_stamp(process.pid), "name": name})
    private_json(Path(state["root"]) / "state.json", state)
    return process


def stop(state):
    for process in reversed(state.get("processes", [])):
        pid = process["pid"]
        if not process["stamp"] or process_stamp(pid) != process["stamp"]:
            continue
        with contextlib.suppress(ProcessLookupError):
            os.killpg(pid, signal.SIGTERM)
        deadline = time.monotonic() + 8
        while time.monotonic() < deadline and process_stamp(pid) == process["stamp"]:
            time.sleep(.1)
        if process_stamp(pid) == process["stamp"]:
            with contextlib.suppress(ProcessLookupError):
                os.killpg(pid, signal.SIGKILL)
    cluster = Path(state["root"]) / "postgres"
    if (cluster / "postmaster.pid").exists():
        run([Path(state["pg_bin"]) / "pg_ctl", "-D", cluster, "-m", "fast", "-w", "stop"], pg_env(state), log=subprocess.DEVNULL)
    state["processes"] = []
    state["running"] = False
    private_json(Path(state["root"]) / "state.json", state)


def start(base, args):
    state_file = base / "state.json"
    if state_file.exists():
        old = load_state(base)
        if old.get("running"):
            raise RuntimeError("Lab already marked running; use status or stop first")
    selected = args.profile.expanduser().resolve()
    config = profile(selected)
    for directory in ("bin", "logs", "secrets", "data", "artifacts", "socket"):
        (base / directory).mkdir(exist_ok=True, mode=0o700)
    password_file = base / "secrets/database-password"
    if not password_file.exists():
        password_file.write_text(secrets.token_urlsafe(32))
        password_file.chmod(0o600)
    master_key = base / "secrets/master-key"
    if not master_key.exists():
        master_key.write_text(secrets.token_urlsafe(48))
        master_key.chmod(0o600)
    state = {"format": 1, "root": str(base), "checkout": str(ROOT), "running": True, "processes": [], "pg_bin": str(pg_bin()), "pg_port": port(), "url": f"http://127.0.0.1:{port()}", "parser_url": f"http://127.0.0.1:{port()}", "password_file": str(password_file), "profile": str(selected), "model": config["model"]}
    private_json(state_file, state)
    env = pg_env(state)
    pg = Path(state["pg_bin"])
    try:
        with open(base / "logs/build.log", "ab", buffering=0) as log:
            print("Building native server and parser from this checkout…", flush=True)
            for module, command, name in (("backend", "improver", "improver"), ("document-parser", "document-parser", "document-parser")):
                run(["go", "build", "-o", base / "bin" / name, "./cmd/" + command], env, cwd=ROOT / module, log=log)
        cluster = base / "postgres"
        with open(base / "logs/postgres-bootstrap.log", "ab", buffering=0) as log:
            if not (cluster / "PG_VERSION").exists():
                run([pg / "initdb", "-D", cluster, "-U", "llm_lab", "--encoding=UTF8", "--locale=" + args.locale, "--auth-local=trust", "--auth-host=scram-sha-256", "--pwfile=" + str(password_file)], env, log=log)
            run([pg / "pg_ctl", "-D", cluster, "-l", base / "logs/postgres.log", "-o", f"-h 127.0.0.1 -p {state['pg_port']} -k {base / 'socket'}", "-w", "start"], env, log=log)
            lower = subprocess.check_output([str(pg / "psql"), "-d", "postgres", "-Atqc", "SELECT current_setting('server_encoding') || ':' || lower('Таблица')"], env=env, text=True).strip()
            if lower != "UTF8:таблица":
                raise RuntimeError("PostgreSQL Cyrillic UTF8 locale check failed")
            for database in ("llm_lab", "llm_lab_tests"):
                found = subprocess.check_output([str(pg / "psql"), "-d", "postgres", "-Atqc", f"SELECT 1 FROM pg_database WHERE datname='{database}'"], env=env, text=True).strip()
                if not found:
                    run([pg / "createdb", "-T", "template0", database], env, log=log)
                run([pg / "psql", "-d", database, "-c", "CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public"], env, log=log)
        env = runtime_env(state)
        with open(base / "logs/migrate.log", "ab", buffering=0) as log:
            run([base / "bin/improver", "migrate"], env, log=log)
        parser = launch(state, [base / "bin/document-parser", "serve", "--listen", state["parser_url"].removeprefix("http://")], env, "parser")
        server = launch(state, [base / "bin/improver", "serve"], env, "server")
        wait_ready(state["url"] + "/health/ready", [server, parser])
        wait_ready(state["parser_url"] + "/health", [parser])
        api(state, "PUT", "/api/v1/admin/settings", {"settings": {"llm": config.get("defaults", {}), "ai_instructions": ""}})
        existing = api(state, "GET", "/api/v1/admin/llm/connections")["items"]
        previous = next((item for item in existing if item.get("label") == "Headless lab"), None)
        route = "/api/v1/admin/llm/connections" + ("/" + previous["id"] if previous else "")
        connection = api(state, "PUT" if previous else "POST", route, {"label": "Headless lab", "enabled": True, **{key: config.get(key, {} if key == "settings" else "") for key in ("provider", "base_url", "model", "api_key", "settings")}})
        api(state, "POST", "/api/v1/admin/llm/connections/" + connection["id"] + "/default", {})
        launch(state, [base / "bin/improver", "worker"], env, "worker")
        print(json.dumps({"url": state["url"], "model": state["model"], "state": str(state_file), "editor_runtime": bool(env.get("SECRETARY_EDITOR_RUNTIME"))}, ensure_ascii=False), flush=True)
    except BaseException:
        stop(state)
        raise


def load_state(base):
    state = json.loads((base / "state.json").read_text())
    if state.get("format") != 1 or state.get("root") != str(base) or state.get("checkout") != str(ROOT):
        raise RuntimeError("State does not belong to this lab checkout")
    return state


def artifacts(state, name):
    directory = Path(state["root"]) / "artifacts" / (dt.datetime.now().strftime("%Y%m%d-%H%M%S-%f") + "-" + name)
    directory.mkdir(mode=0o700)
    return directory


@contextlib.contextmanager
def debug_capture(state, path):
    address = urllib.parse.urlsplit(state["url"])
    connection = http.client.HTTPConnection(address.hostname, address.port, timeout=30)
    connection.request("GET", "/api/v1/chat/debug/live")
    stream_socket = connection.sock
    stream = connection.getresponse()
    if stream.status != 200:
        connection.close()
        raise RuntimeError("Cannot subscribe to the lab debug stream")
    def capture():
        try:
            with open(path, "wb") as out:
                while line := stream.readline():
                    out.write(line)
                    out.flush()
        except (OSError, ValueError, http.client.HTTPException):
            pass
    thread = threading.Thread(target=capture, daemon=True)
    thread.start()
    try:
        yield
    finally:
        # Unblock the reader before closing HTTPResponse; concurrent close and
        # readline race in the chunked HTTP decoder (and can wait for a ping).
        if stream_socket is not None:
            with contextlib.suppress(OSError):
                stream_socket.shutdown(socket.SHUT_RDWR)
        thread.join(timeout=3)
        stream.close()
        connection.close()


def chat(state, args):
    directory = artifacts(state, "chat")
    session = args.session or api(state, "POST", "/api/v1/chat/sessions", {"title": "Headless concept", "tag_ids": [], "all_projects": False})["id"]
    # Subscribe before submitting so the initial request is captured too.
    with debug_capture(state, directory / "debug.sse"):
        request = api(state, "POST", "/api/v1/chat/requests", {"session_id": session, "query": args.query, "debug": True})
        request_id = request["id"]
        print(f"request={request_id} session={session} artifacts={directory}", flush=True)
        deadline = time.monotonic() + args.timeout
        row = {}
        try:
            while time.monotonic() < deadline:
                row = api(state, "GET", "/api/v1/chat/requests/" + request_id)
                if row.get("status") in ("COMPLETED", "FAILED", "CANCELLED") or row.get("work_state") == "waiting_user" or row.get("control_state") == "PAUSED":
                    break
                time.sleep(.5)
            else:
                raise TimeoutError("Chat deadline exceeded")
        except BaseException:
            api(state, "POST", "/api/v1/chat/requests/" + request_id + "/control", {"action": "cancel"})
            raise
        finally:
            private_json(directory / "request.json", row)
            private_json(directory / "execution.json", api(state, "GET", "/api/v1/chat/requests/" + request_id + "/execution"))
    print(json.dumps({"status": row.get("status"), "work_state": row.get("work_state"), "answer": row.get("answer"), "session_id": session}, ensure_ascii=False, indent=2))
    return 0 if row.get("status") == "COMPLETED" or row.get("work_state") == "waiting_user" else 1


def tests(state, args):
    directory = artifacts(state, args.suite)
    env = runtime_env(state)
    env.update(LIVE_LLM_ARTIFACT_DIR=str(directory), LIVE_LLM_TRACE_DIR=str(directory / "wire"))
    if args.request:
        env["LIVE_LLM_REPLAY_FILE"] = str(args.request.expanduser().resolve())
    suites = json.loads((ROOT / "regression/live/suites.json").read_text())
    suite = suites[args.suite]
    expression = args.run or suite["run"]
    command = ["go", "test", "-json", "-count=1", "-timeout=" + args.timeout, "-tags=" + suite["tags"], "./internal/server", "-run", expression]
    print(f"Suite={args.suite} model={state['model']} artifacts={directory}", flush=True)
    passed = failed = skipped = 0
    results = []
    process = subprocess.Popen(command, cwd=ROOT / "backend", env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, start_new_session=True)
    try:
        with open(directory / "go-test.jsonl", "w") as log:
            for line in process.stdout:
                log.write(line)
                log.flush()
                try:
                    event = json.loads(line)
                except ValueError:
                    print(line, end="", flush=True)
                    continue
                if event.get("Action") == "output":
                    print(event["Output"], end="", flush=True)
                if event.get("Test") and "/" not in event["Test"]:
                    passed += event.get("Action") == "pass"
                    failed += event.get("Action") == "fail"
                    skipped += event.get("Action") == "skip"
                if event.get("Test") and event.get("Action") in ("pass", "fail", "skip"):
                    results.append({"test":event["Test"],"result":event["Action"],"seconds":event.get("Elapsed")})
        code = process.wait()
    except BaseException:
        with contextlib.suppress(ProcessLookupError):
            os.killpg(process.pid, signal.SIGINT)
        try:
            process.wait(timeout=15)
        except subprocess.TimeoutExpired:
            with contextlib.suppress(ProcessLookupError):
                os.killpg(process.pid, signal.SIGKILL)
            process.wait()
        raise
    skipped = sum(r["result"] == "skip" for r in results)
    exit_code = code or (0 if passed and not skipped else 1)
    summary = {"suite": args.suite, "run": expression, "model": state["model"], "passed": passed, "failed": failed, "skipped": skipped, "go_exit_code": code, "exit_code": exit_code}
    if args.suite == "regressions":
        summary["cases_passed"] = sum(r["result"]=="pass" and r["test"].endswith(".json") for r in results)
    private_json(directory / "summary.json", {**summary,"tests":results})
    print(json.dumps(summary), flush=True)
    return exit_code


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--state-dir", type=Path, default=ROOT / "dist/llm-lab")
    commands = parser.add_subparsers(dest="command", required=True)
    importer = commands.add_parser("import-profile")
    importer.add_argument("--source-data-dir", type=Path, required=True)
    importer.add_argument("--profile", type=Path, default=DEFAULT_PROFILE)
    starter = commands.add_parser("start")
    starter.add_argument("--profile", type=Path, default=DEFAULT_PROFILE)
    starter.add_argument("--locale", default="en_US.UTF-8")
    commands.add_parser("stop")
    commands.add_parser("status")
    cancel = commands.add_parser("cancel")
    cancel.add_argument("request_id")
    talk = commands.add_parser("chat")
    talk.add_argument("query")
    talk.add_argument("--session")
    talk.add_argument("--timeout", type=int, default=900)
    test = commands.add_parser("test")
    test.add_argument("--suite", choices=tuple(json.loads((ROOT / "regression/live/suites.json").read_text())), default="live")
    test.add_argument("--request", type=Path, help="Captured wire request for the replay suite")
    test.add_argument("--run", help="Go test name regex; selected tests must actually execute")
    test.add_argument("--timeout", default="20m")
    install = commands.add_parser("plugin")
    install.add_argument("package", type=Path)
    args = parser.parse_args()
    base = args.state_dir.expanduser().resolve()
    if not base.is_relative_to(ROOT / "dist") or base == ROOT / "dist":
        raise RuntimeError("Lab state must be a separate directory under this checkout's dist/")
    base.mkdir(parents=True, exist_ok=True, mode=0o700)
    if args.command == "import-profile":
        output = args.profile.expanduser().resolve()
        if output.is_relative_to(ROOT):
            raise RuntimeError("Keep private profiles outside the repository")
        run(["go", "run", "./cmd/llm-lab-profile", "--source-data-dir", args.source_data_dir.expanduser().resolve(), "--output", output], tool_env(), cwd=ROOT / "backend")
        return 0
    with open(base / ".lock", "w") as lock:
        try:
            if args.command not in ("status", "cancel"):
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise RuntimeError("Another lab command is active") from None
        if args.command == "start":
            start(base, args)
            return 0
        state = load_state(base)
        if args.command == "cancel":
            import uuid
            request_id = str(uuid.UUID(args.request_id))
            api(state,"POST","/api/v1/chat/requests/" + request_id + "/control", {"action":"cancel"})
            print("Lab request cancelled")
        elif args.command == "stop":
            stop(state)
            print("Lab stopped; data and artifacts preserved")
        elif args.command == "status":
            health = False
            if state.get("running"):
                try:
                    wait_ready(state["url"] + "/health/ready", timeout=1)
                    health = True
                except RuntimeError:
                    pass
            print(json.dumps({"running": health, "url": state["url"], "model": state["model"], "processes": [{"name": p["name"], "alive": process_stamp(p["pid"]) == p["stamp"]} for p in state["processes"]]}, indent=2))
            return 0 if health else 1
        elif not state.get("running"):
            raise RuntimeError("Start the lab first")
        elif args.command == "chat":
            return chat(state, args)
        elif args.command == "test":
            return tests(state, args)
        elif args.command == "plugin":
            package = args.package.resolve()
            result = api(state, "POST", "/api/v1/admin/plugins/packages", raw=package.read_bytes(), filename=package.name)
            print(json.dumps({k: result.get(k) for k in ("id", "package_version", "package_sha256", "enabled")}, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except KeyboardInterrupt:
        print("Interrupted; lab services remain available", file=sys.stderr)
        raise SystemExit(130)
    except (RuntimeError, OSError, ValueError) as error:
        # OSError text can contain a user-supplied URL with credentials.
        print(str(error) if isinstance(error, RuntimeError) else f"Lab {type(error).__name__}; check paths, permissions and logs", file=sys.stderr)
        raise SystemExit(1)
