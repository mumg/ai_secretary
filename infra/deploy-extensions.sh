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

echo 'Upload the package on the Plugins settings tab, configure Tabs credentials, then activate it.'
echo 'Stop the former extensions container before activation if it is still running.'
