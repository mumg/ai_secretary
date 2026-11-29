#!/usr/bin/env bash
set -euo pipefail

if [[ "${GITHUB_ACTIONS:-}" != true ]]; then
  echo 'Release publication is allowed only in GitHub Actions' >&2
  exit 1
fi

: "${GH_TOKEN:?GitHub Actions token is required}"
: "${GITHUB_SHA:?GITHUB_SHA is required}"

repo='mumg/ai_secretary'
tag="$1"
title="$2"
description="$3"
shift 3

if [[ "${GITHUB_REPOSITORY:-}" != "$repo" || ! "$GITHUB_SHA" =~ ^[a-f0-9]{40}$ || ! "$tag" =~ ^[a-z0-9][a-z0-9.-]*$ ]]; then
  echo 'Invalid release repository, source commit or tag' >&2
  exit 1
fi

if [[ "$description" == *'Инструкция:'* || "$description" == *'EXE пока не подписан сертификатом Authenticode.'* ]]; then
  echo 'Release notes contain retired installation boilerplate' >&2
  exit 1
fi

if [[ "$#" -eq 0 ]]; then
  echo 'At least one release asset is required' >&2
  exit 1
fi

# Keep the uploaded asset set separate from GitHub's generated source archives.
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
notes="$description"$'\n\n'"$source_line"
# Support releases identify their build in the tag and client filename. Keep
# their public description exactly as supplied, without a technical footer.
support_tag=false
if [[ "$tag" =~ ^windows-support-v[0-9]+\.[0-9]+\.[0-9]+-${GITHUB_SHA:0:12}$ ]]; then
  support_tag=true
  notes="$description"
fi
existing_release=false
if release_body="$(gh release view "$tag" --repo "$repo" --json body --jq .body 2>/dev/null)"; then
  if ! grep -Fxq "$source_line" <<< "$release_body" && ! { [[ "$support_tag" == true ]] && [[ "$release_body" == "$description" ]]; }; then
    echo "Release $tag already exists for another source commit" >&2
    exit 1
  fi
  existing_release=true
fi

tag_ref="refs/tags/$tag"
object_query='[.type, .sha] | @tsv'
read_tag() {
  gh api "repos/$repo/git/matching-refs/tags/$tag" \
    --jq ".[] | select(.ref == \"$tag_ref\") | .object | $object_query"
}

tag_object="$(read_tag)"
if [[ -z "$tag_object" && "$existing_release" == false ]]; then
  # A competing publication can create the ref first. Read its target on failure.
  if ! tag_object="$(gh api --method POST "repos/$repo/git/refs" \
    -f "ref=$tag_ref" -f "sha=$GITHUB_SHA" --jq ".object | $object_query")"; then
    tag_object="$(read_tag)"
  fi
fi
read -r object_type object_sha <<< "$tag_object"
for ((depth=0; depth<16; depth++)); do
  [[ "$object_type" == tag && "$object_sha" =~ ^[a-f0-9]{40}$ ]] || break
  tag_object="$(gh api "repos/$repo/git/tags/$object_sha" --jq ".object | $object_query")"
  read -r object_type object_sha <<< "$tag_object"
done
if [[ "$object_type" != commit || "$object_sha" != "$GITHUB_SHA" ]]; then
  echo "Release tag $tag does not point to the source commit" >&2
  exit 1
fi

if [[ "$existing_release" == true ]]; then
  echo "Release $tag already exists for this source commit"
  exit 0
fi

gh release create "$tag" "$@" --repo "$repo" --verify-tag \
  --title "$title" --latest=false \
  --notes "$notes"
