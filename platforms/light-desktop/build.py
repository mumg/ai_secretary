#!/usr/bin/env python3
"""Build the web-only Electron client and its small gateway transport."""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess


HERE = Path(__file__).resolve().parent
ROOT = HERE.parent.parent
BIN = HERE / "bin"


def run(*args: str, cwd: Path = HERE, env: dict[str, str] | None = None) -> None:
    subprocess.run(args, cwd=cwd, env=env, check=True)


def check_version() -> str:
    version = (ROOT / "version").read_text(encoding="utf-8").strip()
    package = json.loads((HERE / "package.json").read_text(encoding="utf-8"))
    lock = json.loads((HERE / "package-lock.json").read_text(encoding="utf-8"))
    if (package["version"] != version or lock["version"] != version
            or lock["packages"][""]["version"] != version):
        raise ValueError("Light desktop version differs from root version")
    return version


def bridge(goos: str, goarch: str, output: Path) -> None:
    env = {**os.environ, "CGO_ENABLED": "0", "GOOS": goos, "GOARCH": goarch}
    run("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", str(output),
        "./cmd/secretary-light-bridge", cwd=ROOT / "backend", env=env)


def main() -> None:
    parser = argparse.ArgumentParser()
    host = platform.system()
    parser.add_argument("--platform", choices=("mac", "win", "linux"),
                        default={"Darwin": "mac", "Windows": "win", "Linux": "linux"}.get(host, "linux"))
    parser.add_argument("--prepare-only", action="store_true")
    args = parser.parse_args()
    check_version()
    if args.platform == "linux" and (platform.system() != "Linux" or platform.machine() != "x86_64"):
        raise SystemExit("Build Linux Remote packages on a Linux x86_64 host")
    BIN.mkdir(exist_ok=True)
    if args.platform == "mac":
        (BIN / "secretary-light-bridge.exe").unlink(missing_ok=True)
        arm = BIN / "bridge-arm64"
        intel = BIN / "bridge-amd64"
        bridge("darwin", "arm64", arm)
        bridge("darwin", "amd64", intel)
        run("lipo", "-create", str(arm), str(intel), "-output", str(BIN / "secretary-light-bridge"))
        arm.unlink()
        intel.unlink()
    elif args.platform == "win":
        (BIN / "secretary-light-bridge").unlink(missing_ok=True)
        bridge("windows", "amd64", BIN / "secretary-light-bridge.exe")
    else:
        (BIN / "secretary-light-bridge.exe").unlink(missing_ok=True)
        (BIN / "secretary-light-bridge").unlink(missing_ok=True)
        bridge("linux", "amd64", BIN / "secretary-light-bridge")
    if args.prepare_only:
        return
    npm = shutil.which("npm.cmd" if os.name == "nt" else "npm")
    if not npm:
        raise RuntimeError("npm is required")
    if not (HERE / "node_modules").exists():
        run(npm, "ci")
    command = [npm, "exec", "--", "electron-builder", "--config", "electron-builder.cjs"]
    command += ({"mac": ["--mac", "dmg", "--universal"],
                 "win": ["--win", "--x64"],
                 "linux": ["--linux", "AppImage", "deb", "rpm", "--x64"]}[args.platform])
    run(*command, "--publish", "never")


if __name__ == "__main__":
    main()
