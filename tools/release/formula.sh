#!/usr/bin/env bash
# Prints the Homebrew formula for a built release.
#   tools/release/formula.sh 0.1.0 dist/release/checksums.txt
set -euo pipefail

version=${1:-} sums=${2:-}
if ! [[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ && -f $sums ]]; then
  echo "usage: formula.sh VERSION CHECKSUMS" >&2
  exit 2
fi
sum() {
  local s
  s=$(awk -v f="hexrex_darwin_$1.tar.gz" '$2 == f { print $1 }' "$sums")
  if ! [[ $s =~ ^[0-9a-f]{64}$ ]]; then
    echo "no checksum for $1 in $sums" >&2
    exit 1
  fi
  echo "$s"
}
arm64=$(sum arm64)
amd64=$(sum amd64)
sed -e "s/@VERSION@/$version/g" -e "s/@ARM64@/$arm64/" -e "s/@AMD64@/$amd64/" "$(dirname "$0")/../../packaging/homebrew/hexrex.rb.in"
