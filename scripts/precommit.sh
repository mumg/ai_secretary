#!/usr/bin/env bash
set -euo pipefail

ROOT="$(git rev-parse --show-toplevel)"
cd "$ROOT"

step() { printf '\n==> %s\n' "$1"; }
require() { command -v "$1" >/dev/null || { echo "Missing required command: $1" >&2; exit 1; }; }

require git
require python3
require go
require node
require npm

# Tests run against the worktree. Refuse a commit if its staged snapshot differs
# from the files being tested.
if ! git diff --quiet; then
  echo 'Unstaged tracked changes remain; stage or discard them before committing.' >&2
  exit 1
fi
git diff --cached --check

step 'Release and generated-source checks'
python3 platforms/windows/build.py --check-version
python3 scripts/check_changelog.py
if [[ "$(git branch --show-current)" == devel ]]; then
  echo 'LLM release manifest is checked after the devel backlog receives a version on main.'
else
  python3 scripts/update_llm_manifest.py --check
fi
python3 localization/generate.py --check
python3 scripts/sync_user_guide.py --check

step 'Python test environment'
PYTHON="${PRECOMMIT_PYTHON:-$ROOT/.venv/precommit/bin/python}"
if [[ -z "${PRECOMMIT_PYTHON:-}" ]]; then
  if [[ ! -x "$PYTHON" ]]; then
    python3 -m venv "$ROOT/.venv/precommit"
  fi
  if ! "$PYTHON" -c 'import openpyxl, pypdf, docx, reportlab' >/dev/null 2>&1; then
    "$PYTHON" -m pip install -r document-parser/tools/requirements-fixtures.txt
  fi
fi

step 'Python tests'
"$PYTHON" -m unittest discover -s embedding-service -p 'test_*.py' -v
"$PYTHON" -m unittest discover -s tests -p 'test_*.py' -v
"$PYTHON" -m unittest discover -s platforms/windows/tests -p 'test_*.py' -v
"$PYTHON" -m unittest discover -s platforms/macos/tests -p 'test_*.py' -v
"$PYTHON" -m unittest discover -s document-parser/tests -p 'test_*.py' -v
"$PYTHON" -m unittest discover -s platforms/android/scripts -p 'test_*.py' -v
"$PYTHON" -m unittest discover -s regression -p 'test_*.py' -v

step 'Browser extension and JavaScript tests'
"$PYTHON" platforms/browser-extension/build.py
if [[ ! -d platforms/web/node_modules ]]; then npm ci --prefix platforms/web --no-audit --no-fund; fi
if [[ ! -d platforms/macos/node_modules ]]; then npm ci --prefix platforms/macos --no-audit --no-fund; fi
npm run check --prefix platforms/web
npm test --prefix platforms/web
npm test --prefix platforms/macos
node --test plugins/mts_link/*.test.mjs
node --test plugins/gitlab/*.test.mjs
node --test plugins/confluence/*.test.mjs
node --test plugins/jira/*.test.mjs
if [[ ! -d plugins/office/node_modules ]]; then npm ci --ignore-scripts --prefix plugins/office --no-audit --no-fund; fi
npm test --prefix plugins/office
npm run build --prefix plugins/office
python3 plugins/office/build_plugin.py

if [[ ! -d plugins/plantuml/node_modules ]]; then npm ci --ignore-scripts --prefix plugins/plantuml --no-audit --no-fund; fi
npm run build --prefix plugins/plantuml
npm test --prefix plugins/plantuml
python3 plugins/plantuml/build_plugin.py

step 'Mermaid plugin'
if [[ ! -d plugins/mermaid/node_modules ]]; then npm ci --ignore-scripts --prefix plugins/mermaid --no-audit --no-fund; fi
npm run build --prefix plugins/mermaid
npm test --prefix plugins/mermaid
python3 plugins/mermaid/build_plugin.py

step 'Editor plugin'
if [[ ! -d plugins/drawio/node_modules ]]; then npm ci --ignore-scripts --prefix plugins/drawio --no-audit --no-fund; fi
npm run build --prefix plugins/drawio
npm test --prefix plugins/drawio
python3 plugins/drawio/build_plugin.py

step 'PostgreSQL for Go integration tests'
DB_CONTAINER=''
cleanup() {
  if [[ -n "$DB_CONTAINER" ]]; then docker rm -f "$DB_CONTAINER" >/dev/null 2>&1 || true; fi
}
trap cleanup EXIT
if [[ -z "${TEST_DATABASE_URL:-}" ]]; then
  require docker
  DB_CONTAINER="improver-precommit-$$"
  docker run --rm -d --name "$DB_CONTAINER" -e POSTGRES_PASSWORD=test \
    -e POSTGRES_INITDB_ARGS='--encoding=UTF8 --locale=C.UTF-8' -e POSTGRES_DB=precommit -p 127.0.0.1::5432 pgvector/pgvector:pg17@sha256:ac08538c6f8b9904c33c8224c5e5706dbe760aca29db1d096972b4052c22a75d >/dev/null
  for attempt in {1..30}; do
    if docker exec "$DB_CONTAINER" psql -U postgres -d precommit -Atqc 'SELECT 1' >/dev/null 2>&1; then break; fi
    if [[ "$attempt" == 30 ]]; then echo 'PostgreSQL did not become ready' >&2; exit 1; fi
    sleep 1
  done
  docker exec "$DB_CONTAINER" psql -U postgres -d precommit \
    -c 'CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public' >/dev/null
  [[ "$(docker exec "$DB_CONTAINER" psql -U postgres -d precommit -Atqc "SELECT lower('Таблица')")" == 'таблица' ]] || { echo 'PostgreSQL locale check failed' >&2; exit 1; }
  port="$(docker port "$DB_CONTAINER" 5432/tcp | tail -1)"
  port="${port##*:}"
  export TEST_DATABASE_URL="postgres://postgres:test@127.0.0.1:$port/precommit?sslmode=disable"
fi

go_timeout="${PRECOMMIT_GO_TIMEOUT:-30m}"
for module in backend document-parser platforms/windows; do
  step "Go vet and race tests: $module"
  (cd "$module" && go vet ./... && go test -race -timeout="$go_timeout" ./...)
done

step 'Local reported processing regressions'
(cd backend && go test -tags regression -race -timeout="$go_timeout" ./internal/server -run '^TestReported' -count=1)

step 'Android unit tests'
require java
if [[ -z "${ANDROID_HOME:-}" && -d "$HOME/Library/Android/sdk" ]]; then
  export ANDROID_HOME="$HOME/Library/Android/sdk"
fi
(cd platforms/android && ./gradlew :app:testDebugUnitTest --no-daemon)

step 'All pre-commit checks passed'
