#!/usr/bin/env bash
set -euo pipefail

folder=${1:-.github/workflows}
lines=$(grep -rnE '(^|[[:space:]{,"'\''-])uses"?'\''?[[:space:]]*:' "$folder" || true)
if [[ -z $lines ]]; then
  echo "found no actions in $folder" >&2
  exit 1
fi
bad=$(grep -vE 'uses: (\./[^ @]+|[A-Za-z0-9_./-]+@[0-9a-f]{40} +# v[0-9]+(\.[0-9]+)*)$' <<<"$lines" || true)
if [[ -n $bad ]]; then
  printf 'not pinned to a commit hash with a version comment:\n%s\n' "$bad" >&2
  exit 1
fi
