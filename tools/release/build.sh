#!/usr/bin/env bash
# Builds the release files: one archive per kind of Mac, and their checksums.
#   tools/release/build.sh 0.1.0 dist/release
set -euo pipefail

version=${1:-} out=${2:-}
if ! [[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ && -n $out && $# -eq 2 ]]; then
  echo "usage: build.sh VERSION FOLDER, with a version like 0.1.0 or 0.1.0-beta.1" >&2
  exit 2
fi
if [[ $(uname) != Darwin ]]; then
  echo "build.sh needs macOS" >&2
  exit 1
fi
mkdir -p "$out"
out=$(cd "$out" && pwd)
if [[ -n $(ls -A "$out") ]]; then
  echo "$out isn't empty" >&2
  exit 1
fi
cd "$(dirname "$0")/../.."
unset GOROOT GOFLAGS

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

pack() {
  local arch=$1 dir=$work/$1 module folder text
  mkdir -p "$dir/lua" "$dir/licenses/go" "$dir/licenses/themes"
  export CGO_ENABLED=0 GOOS=darwin GOARCH=$arch
  go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$dir/hexrex" ./cmd/hexrex
  cp lua/hexrex.lua "$dir/lua/"
  cp LICENSE THEMES.md "$dir/"
  cp data/licenses/*.txt "$dir/licenses/themes/"
  # Homebrew keeps Go's license one folder above the rest of Go.
  text=$(go env GOROOT)
  if [[ ! -f $text/LICENSE ]]; then text=$(dirname "$text"); fi
  grep -q 'The Go Authors' "$text/LICENSE"
  cp "$text/LICENSE" "$dir/licenses/go/go.txt"
  # Every library that's in the program, with its own license text.
  go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/hexrex | sort -u >"$work/$arch.modules"
  while read -r module folder; do
    [[ -n $module ]] || continue
    text=$(find "$folder" -maxdepth 1 -type f \( -iname 'license*' -o -iname 'copying*' -o -iname 'notice*' \) | sort)
    if [[ -z $text ]]; then
      echo "$module has no license file" >&2
      return 1
    fi
    while read -r f; do cat "$f"; echo; done <<<"$text" >"$dir/licenses/go/${module//\//_}.txt"
  done <"$work/$arch.modules"

  chmod 755 "$dir/hexrex"
  find "$dir" -type f ! -name hexrex -exec chmod 644 {} +
  # The same source gives the same archive: fixed dates, order and owner.
  find "$dir" -exec touch -h -t 200001010000 {} +
  (cd "$dir" && find . -type f | sed 's|^\./||' | LC_ALL=C sort >"$work/$arch.files")
  COPYFILE_DISABLE=1 tar --format ustar --no-xattrs --uid 0 --gid 0 --uname '' --gname '' \
    -cf "$work/$arch.tar" -C "$dir" -T "$work/$arch.files"
  gzip -9 -n <"$work/$arch.tar" >"$work/hexrex_darwin_$arch.tar.gz"
}

pack arm64 &
first=$!
pack amd64 &
second=$!
failed=0
wait "$first" || failed=1
wait "$second" || failed=1
[[ $failed == 0 ]] || exit 1

(cd "$work" && shasum -a 256 hexrex_darwin_amd64.tar.gz hexrex_darwin_arm64.tar.gz >checksums.txt)
mv "$work"/hexrex_darwin_*.tar.gz "$work/checksums.txt" "$out/"
