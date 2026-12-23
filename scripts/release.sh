#!/bin/sh
# Builds a release for every supported computer:
#   <RELEASE_DIR>/tickr-<version>-linux-x64.tar.gz
#   <RELEASE_DIR>/tickr-<version>-macos-arm64.tar.gz
#   <RELEASE_DIR>/tickr-<version>-macos-x64.tar.gz
#   <RELEASE_DIR>/tickr-<version>-windows-x64.zip
#   <RELEASE_DIR>/SHA256SUMS.txt                  checksums of these four
#   <RELEASE_DIR>/tickr-<version>-linux-<arch>/   unpacked, for this computer
# RELEASE_DIR defaults to "Release" inside the project (ignored by git).
# "tickr --update" installs the newest unpacked folder from here. Only that
# folder's program remembers RELEASE_DIR; the archives hold no local paths.
# Keeps the 5 newest releases and removes older ones. Needs python3 (for zip).
set -eu
export TZ=UTC
cd "$(dirname "$0")/.."
version=${VERSION:-$(sed -n 's/^VERSION := //p' Makefile)}
[ -n "$version" ] || { echo "could not read the version" >&2; exit 1; }
release_dir=${RELEASE_DIR:-"Release"}
mkdir -p "$release_dir"
release_dir=$(CDPATH= cd -P -- "$release_dir" && pwd)

for f in "$release_dir/tickr-$version-"*; do
  [ -e "$f" ] || continue
  echo "$f already exists. Bump the version or remove it yourself; nothing was changed." >&2
  exit 1
done

# Every download must carry the licences, so a missing file stops the release.
docs="README.md CHANGELOG.md LICENSE THIRD_PARTY_LICENSES.txt FONT_LICENSES.txt"
for f in $docs; do
  [ -f "$f" ] || { echo "$f is missing; nothing was changed." >&2; exit 1; }
done

go vet ./...
go test ./... -count=1
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

# label GOARCH: the name used in file names (amd64 is shown as x64).
label() { case $1 in amd64) echo x64 ;; *) echo "$1" ;; esac; }

# build GOOS GOARCH OUTPUT [extra ldflags]
build() {
  CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X main.version=$version ${4:-}" -o "$3" ./cmd/tickr
}

# fill DIR: add the documents that go with every download.
fill() {
  for f in $docs; do
    cp "$f" "$1/"
    chmod 644 "$1/$f"
  done
}

# unixdir GOOS GOARCH DIR [extra ldflags]: a complete Linux or macOS folder.
unixdir() {
  mkdir -p "$3"
  build "$1" "$2" "$3/tickr" "${4:-}"
  fill "$3"
  cp scripts/install.sh scripts/uninstall.sh "$3/"
  chmod 755 "$3" "$3/tickr" "$3/install.sh" "$3/uninstall.sh"
}

archives=
for target in linux/amd64 darwin/arm64 darwin/amd64 windows/amd64; do
  os=${target%/*}
  arch=${target#*/}
  case $os in darwin) shown=macos ;; *) shown=$os ;; esac
  name="tickr-$version-$shown-$(label "$arch")"
  if [ "$os" = windows ]; then
    mkdir -p "$stage/$name"
    build "$os" "$arch" "$stage/$name/tickr.exe"
    fill "$stage/$name"
    archive="$name.zip"
    (cd "$stage" && python3 -m zipfile -c "$archive" "$name")
  else
    unixdir "$os" "$arch" "$stage/$name"
    archive="$name.tar.gz"
    (cd "$stage" && tar --owner=0 --group=0 --numeric-owner -czf "$archive" "$name")
  fi
  archives="$archives $archive"
done

# The unpacked folder for "tickr --update" on this computer.
host=$(go env GOHOSTARCH)
local_name="tickr-$version-linux-$(label "$host")"
unixdir linux "$host" "$stage/local/$local_name" "-X 'main.releaseDir=$release_dir'"
[ "$("$stage/local/$local_name/tickr" --version)" = "tickr $version" ] || { echo "built binary reports the wrong version" >&2; exit 1; }

# shellcheck disable=SC2086 # the names have no spaces
(cd "$stage" && sha256sum $archives > SHA256SUMS.txt && mv $archives SHA256SUMS.txt "$release_dir/")
mv "$stage/local/$local_name" "$release_dir/$local_name"
echo "Release files in $release_dir:"
for a in $archives; do echo "  $a"; done
echo "  SHA256SUMS.txt"
echo "  $local_name/  (for tickr --update)"

# Keep this release and the 4 before it (5 in total). Only files named exactly
# tickr-x.y.z-<system>-<arch>[.tar.gz[.sha256]|.zip] are touched.
keep=${KEEP_RELEASES:-5}
ls -1 "$release_dir" | sed -n 's/^tickr-\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)-linux-[a-z0-9]*\.tar\.gz$/\1/p' | sort -urV | tail -n +"$((keep + 1))" |
while read -r old; do
  # Each name must match exactly, so e.g. "tickr-0.1.0-linux-amd64-backup"
  # is left alone.
  old_re=$(printf '%s' "$old" | sed 's/\./\\./g')
  for f in "$release_dir/tickr-$old-"*; do
    base=$(basename -- "$f")
    if printf '%s\n' "$base" | grep -Eq "^tickr-$old_re-(linux|macos|windows)-[a-z0-9]+(\.tar\.gz(\.sha256)?|\.zip)?\$"; then
      rm -rf -- "$f"
    fi
  done
  echo "Removed old release $old"
done
