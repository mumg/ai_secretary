#!/usr/bin/env bash
set -euo pipefail

if [[ "$#" -ne 3 ]]; then
  echo "Usage: $0 PRIVATE_CASES.json PRIVATE_CONFIG.json PRIVATE_RESULTS.json" >&2
  exit 2
fi

root="$(cd "$(dirname "$0")/.." && pwd)"
for path in "$1" "$2" "$3"; do
  absolute="$(python3 -c 'import os,sys; print(os.path.realpath(sys.argv[1]))' "$path")"
  if [[ "$absolute" == "$root" || "$absolute" == "$root/"* ]]; then
    echo "Private cases, credentials, and results must remain outside the repository" >&2
    exit 2
  fi
done
umask 077
export ANALYSIS_BENCH_CASES="$1"
export ANALYSIS_BENCH_CONFIG="$2"
export ANALYSIS_BENCH_OUTPUT="$3"

db_container=''
cleanup() {
  if [[ -n "$db_container" ]]; then docker rm -f "$db_container" >/dev/null 2>&1 || true; fi
}
trap cleanup EXIT

if [[ -z "${TEST_DATABASE_URL:-}" ]]; then
  db_container="ai-analysis-bench-$$"
  docker run --rm -d --name "$db_container" -e POSTGRES_PASSWORD=test \
    -e POSTGRES_DB=analysis_bench -p 127.0.0.1::5432 postgres:17.6-alpine >/dev/null
  for attempt in {1..30}; do
    if docker exec "$db_container" psql -U postgres -d analysis_bench -Atqc 'SELECT 1' >/dev/null 2>&1; then break; fi
    if [[ "$attempt" == 30 ]]; then echo 'Temporary PostgreSQL did not become ready' >&2; exit 1; fi
    sleep 1
  done
  docker exec "$db_container" psql -U postgres -d analysis_bench \
    -c 'CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public' >/dev/null
  port="$(docker port "$db_container" 5432/tcp | tail -1)"
  port="${port##*:}"
  export TEST_DATABASE_URL="postgres://postgres:test@127.0.0.1:$port/analysis_bench?sslmode=disable"
fi

(cd "$root/backend" && go test -tags livebench ./internal/server -run '^TestLiveAnalysisBenchmark$' -count=1 -v -timeout 4h)
