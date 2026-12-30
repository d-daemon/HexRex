#!/usr/bin/env bash
set -euo pipefail

tag=${1:-} commit=${2:-} main=${3:-origin/main}
if ! [[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "the tag isn't a version like v1.2.3 or v1.2.3-beta.1" >&2
  exit 1
fi
if ! git merge-base --is-ancestor "$commit" "$main"; then
  echo "$tag isn't on main" >&2
  exit 1
fi
if [[ $tag == *-* ]]; then echo prerelease; else echo release; fi
