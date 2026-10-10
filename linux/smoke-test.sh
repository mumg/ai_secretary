#!/usr/bin/env bash
set -euo pipefail

appimage="${1:?Pass the Linux AppImage path}"
appimage="$(realpath "$appimage")"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
label="net.muratov.secretary.smoke.$$"
data="$(mktemp -d '/tmp/AI Secretary smoke XXXXXX')"
work="$(mktemp -d /tmp/ai-secretary-appimage.XXXXXX)"
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
export DBUS_SESSION_BUS_ADDRESS="${DBUS_SESSION_BUS_ADDRESS:-unix:path=$XDG_RUNTIME_DIR/bus}"

cleanup() {
  for part in proxy worker api parser database; do
    systemctl --user disable --now "$label.$part.service" >/dev/null 2>&1 || true
    rm -f "$HOME/.config/systemd/user/$label.$part.service"
  done
  systemctl --user daemon-reload >/dev/null 2>&1 || true
  rm -rf -- "$work" "$data"
}
trap cleanup EXIT

systemctl --user show-environment >/dev/null
cd "$work"
"$appimage" --appimage-extract >/dev/null
test -f squashfs-root/resources/server/release.json
test -f squashfs-root/resources/plugins/plugins.json
AI_SECRETARY_SMOKE_ROOT="$data" AI_SECRETARY_SMOKE_LABEL="$label" \
  timeout 240 xvfb-run -a ./squashfs-root/AppRun --no-sandbox --secretary-smoke-test

python3 - "$data" "$root/version" <<'PY'
import json
from pathlib import Path
import sys
from urllib.request import urlopen

data = Path(sys.argv[1])
version = Path(sys.argv[2]).read_text(encoding='utf8').strip()
state = json.loads((data / 'electron-smoke.json').read_text(encoding='utf8'))
assert state['tabs'] == 6 and state['settings'] > 0 and state['nativeSSO'] and state['pluginAuth']
assert state['node'] == 'undefined' and state['require'] == 'undefined'
assert (data / 'electron-app.png').stat().st_size > 1000
port = json.loads((data / 'connection.json').read_text(encoding='utf8'))['apiPort']
for endpoint, expected in [('/health/live', {'status': 'ok', 'version': version}),
                           ('/health/ready', {'status': 'ready'})]:
    with urlopen(f'http://127.0.0.1:{port}{endpoint}', timeout=10) as response:
        actual = json.load(response)
    assert all(actual.get(key) == value for key, value in expected.items()), actual
print(f'Linux desktop smoke passed for {version}')
PY
