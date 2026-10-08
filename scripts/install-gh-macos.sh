#!/usr/bin/env bash
set -euo pipefail

version=2.102.0
expected_sha256=da922c20d1792e5b2cbf375593d7a658acf034c12c84e007e71c76ef959c337e
archive="$RUNNER_TEMP/gh_${version}_macOS_arm64.zip"
destination="$RUNNER_TEMP/gh_${version}_macOS_arm64"
url="https://github.com/cli/cli/releases/download/v${version}/gh_${version}_macOS_arm64.zip"

curl --fail --location --retry 3 --output "$archive" "$url"
actual_sha256="$(shasum -a 256 "$archive" | cut -d ' ' -f 1)"
if [[ "$actual_sha256" != "$expected_sha256" ]]; then
  echo "GitHub CLI archive checksum mismatch: $actual_sha256" >&2
  exit 1
fi
mkdir -p "$destination"
ditto -x -k "$archive" "$destination"
gh_path="$(find "$destination" -type f -name gh -path '*/bin/gh' -print -quit)"
if [[ -z "$gh_path" ]]; then
  echo 'GitHub CLI executable is missing from archive' >&2
  exit 1
fi
"$gh_path" --version
dirname "$gh_path" >> "$GITHUB_PATH"
