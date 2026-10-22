#!/usr/bin/env bash
set -euo pipefail

: "${GH_TOKEN:?Set RELEASES_TOKEN in the source repository Actions secrets}"
: "${GITHUB_SHA:?GITHUB_SHA is required}"

repo='mumg/ai_secretary_releases'
tag="$1"
title="$2"
description="$3"
shift 3

if [[ "$description" == *'Инструкция:'* || "$description" == *'EXE пока не подписан сертификатом Authenticode.'* ]]; then
  echo 'Release notes contain retired installation boilerplate' >&2
  exit 1
fi

if [[ "$#" -eq 0 ]]; then
  echo 'At least one release asset is required' >&2
  exit 1
fi

# Release repository tags contain only its public README. Reject source archives
# and unexpected files even if a workflow accidentally includes them in a glob.
for asset in "$@"; do
  if [[ ! -f "$asset" ]]; then
    echo "Release asset is missing or is not a regular file: $asset" >&2
    exit 1
  fi
  case "${asset##*/}" in
    AI-Secretary-Diagnose-*|ai-secretary-diagnose-*|ai-secretary-support-relay-*)
      echo 'Private support operator asset refused' >&2; exit 1 ;;
    *.dmg|*.exe|*.apk|*.aab|*.AppImage|*.deb|*.rpm|SHA256SUMS) ;;
    AI-Secretary-Support-Licenses.zip) ;;
    *) echo "Source or unsupported release asset refused: $asset" >&2; exit 1 ;;
  esac
done

source_line="Source commit: $GITHUB_SHA"
if release_body="$(gh release view "$tag" --repo "$repo" --json body --jq .body 2>/dev/null)"; then
  if ! grep -Fxq "$source_line" <<< "$release_body"; then
    echo "Release $tag already exists for another source commit" >&2
    exit 1
  fi
  echo "Release $tag already exists for this source commit"
  exit 0
fi

gh release create "$tag" "$@" --repo "$repo" --target main \
  --title "$title" --latest=false \
  --notes "$description"$'\n\n'"$source_line"
