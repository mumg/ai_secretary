#!/usr/bin/env bash
set -euo pipefail

appimage="$(realpath "${1:?Pass the Remote Linux AppImage path}")"
work="$(mktemp -d /tmp/ai-secretary-remote.XXXXXX)"
trap 'rm -rf -- "$work"' EXIT
cd "$work"
"$appimage" --appimage-extract >/dev/null
test -x squashfs-root/resources/bin/secretary-light-bridge
test -f squashfs-root/resources/web/app.html
export AI_SECRETARY_REMOTE_SMOKE_DIR="$work"
export XDG_CONFIG_HOME="$work/config"
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
timeout 60 xvfb-run -a ./squashfs-root/AppRun --no-sandbox --disable-gpu --secretary-smoke-test
python3 - "$work" <<'PY'
import json
from pathlib import Path
import sys

work = Path(sys.argv[1])
state = json.loads((work / 'remote-smoke.json').read_text(encoding='utf-8'))
assert state['title'] and state['bridge'] and state['web'], state
print('Linux Remote connection window smoke passed')
PY
