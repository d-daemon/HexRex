#!/usr/bin/env bash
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
# Homebrew reads the version from the address, but only one without a suffix.
suffixed=
if [[ $version == *-* ]]; then suffixed=yes; fi
awk -v version="$version" -v suffixed="$suffixed" '
  { print }
  suffixed && $1 == "homepage" { printf "  version \"%s\"\n", version }
' "$(dirname "$0")/../../packaging/homebrew/hexrex.rb.in" |
  sed -e "s/@VERSION@/$version/g" -e "s/@ARM64@/$arm64/" -e "s/@AMD64@/$amd64/"
