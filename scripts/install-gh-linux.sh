#!/usr/bin/env bash
set -euo pipefail

version=2.102.0
expected_sha256=bb766f710eef8ede859c18578c72c327597cd4c8a85b06001b1f3843c6019386
archive="$RUNNER_TEMP/gh_${version}_linux_amd64.tar.gz"
destination="$RUNNER_TEMP/gh_${version}_linux_amd64"
url="https://github.com/cli/cli/releases/download/v${version}/gh_${version}_linux_amd64.tar.gz"

curl --fail --location --retry 3 --output "$archive" "$url"
printf '%s  %s\n' "$expected_sha256" "$archive" | sha256sum --check --status
mkdir -p "$destination"
tar -xzf "$archive" -C "$destination" --strip-components=1
"$destination/bin/gh" --version
printf '%s\n' "$destination/bin" >> "$GITHUB_PATH"
