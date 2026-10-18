#!/bin/sh
# Keep Compose's project directory, .env, secrets and bind mounts at the repo root.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd -P)
cd "$ROOT"
APP_VERSION=${APP_VERSION:-$(tr -d '\r\n' < version)}
export APP_VERSION
exec docker compose --project-directory "$ROOT" -f "$ROOT/platforms/docker/compose.yaml" "$@"
