#!/usr/bin/env bash
# Build the private Tabs source as a host-managed plugin package.
set -euo pipefail

repo_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
source_dir="$repo_dir/extensions/tasks_tabs_new_services"

if [[ ! -f "$source_dir/plugin.mjs" ]]; then
  echo 'Private Tabs plugin sources are unavailable in this checkout.' >&2
  exit 1
fi

node --test "$source_dir/tests/plugin.test.mjs"
python3 "$source_dir/build_plugin.py" \
  --output "$repo_dir/dist/tabs-new-services.secretary-plugin"

echo 'Upload and activate the package on Plugins; add Tabs sources and set each cluster and API_KEY on Sources.'
echo 'Stop the former extensions container before activation if it is still running.'
