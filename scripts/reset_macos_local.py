#!/usr/bin/env python3
"""Reset the current user's macOS AI Secretary installation for a first-run test.

Keeps /Applications/AI Secretary.app and /Applications/secretary-config.json.
Run: python3 scripts/reset_macos_local.py --dry-run
     python3 scripts/reset_macos_local.py --yes
"""

import argparse
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import time


LABEL = "net.muratov.secretary"
SERVICES = ("proxy", "worker", "api", "parser", "database", "ollama")
DATA_DIRS = ("AI Secretary", "ai-secretary-desktop")


def data_paths(home: Path) -> tuple[Path, ...]:
    return tuple(home / "Library" / group / name
                 for group in ("Application Support", "Caches", "Logs")
                 for name in DATA_DIRS)


def remove_data(home: Path) -> None:
    for path in data_paths(home):
        if path.is_symlink():
            raise RuntimeError(f"Refusing to remove symlink: {path}")
    for path in data_paths(home):
        if path.exists():
            shutil.rmtree(path)
            print(f"Removed {path}")


def stop_application(uid: int) -> None:
    result = subprocess.run(["pgrep", "-u", str(uid), "-x", "AI Secretary"],
                            capture_output=True, text=True, check=False)
    if result.returncode not in (0, 1):
        raise RuntimeError(f"pgrep failed: {result.stderr.strip()}")
    pids = [int(line) for line in result.stdout.splitlines()]
    for pid in pids:
        os.kill(pid, signal.SIGTERM)
    for _ in range(50):
        alive = []
        for pid in pids:
            try:
                os.kill(pid, 0)
                alive.append(pid)
            except ProcessLookupError:
                pass
        if not alive:
            return
        time.sleep(0.2)
    raise RuntimeError("AI Secretary did not quit; data was not removed")


def stop_services(home: Path, uid: int) -> None:
    domain = f"gui/{uid}"
    for name in SERVICES:
        target = f"{domain}/{LABEL}.{name}"
        loaded = subprocess.run(["launchctl", "print", target], capture_output=True, check=False)
        if loaded.returncode == 0:
            subprocess.run(["launchctl", "bootout", target], check=True, timeout=90)
            for _ in range(50):
                if subprocess.run(["launchctl", "print", target], capture_output=True, check=False).returncode != 0:
                    break
                time.sleep(0.2)
            else:
                raise RuntimeError(f"Service is still loaded: {target}")
        agent = home / "Library" / "LaunchAgents" / f"{LABEL}.{name}.plist"
        agent.unlink(missing_ok=True)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--dry-run", action="store_true", help="show exactly what would be removed")
    mode.add_argument("--yes", action="store_true", help="stop services and remove local data")
    args = parser.parse_args()
    if sys.platform != "darwin":
        parser.error("This script only runs on macOS")
    if os.geteuid() == 0:
        parser.error("Run as the app user, not with sudo")

    home = Path.home()
    print("Keeps /Applications/AI Secretary.app and /Applications/secretary-config.json")
    for path in data_paths(home):
        if path.exists() or path.is_symlink():
            print(f"Would remove {path}" if args.dry_run else f"Removing {path}")
    if args.dry_run:
        print(f"Would stop {LABEL} services and remove their LaunchAgents")
        return
    stop_application(os.getuid())
    stop_services(home, os.getuid())
    remove_data(home)
    print("Local installation reset. The next app launch will create a fresh database and services.")


if __name__ == "__main__":
    main()
