#!/usr/bin/env bash
set -euo pipefail
ROOT="$(git rev-parse --show-toplevel)"
git -C "$ROOT" config --local core.hooksPath .githooks
printf 'Git pre-commit hook enabled: %s/.githooks/pre-commit\n' "$ROOT"
