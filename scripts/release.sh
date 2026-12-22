#!/bin/sh
# Builds a release:
#   <RELEASE_DIR>/tickr-<version>-linux-<arch>/         unpacked folder
#   <RELEASE_DIR>/tickr-<version>-linux-<arch>.tar.gz   (+ .sha256)
# The folder holds tickr, install.sh, uninstall.sh, README.md, CHANGELOG.md
# and the license files.
# RELEASE_DIR defaults to "Release" inside the project (ignored by git).
# "tickr --update" installs the newest folder from here.
# Keeps the 5 newest releases and removes older ones.
set -eu
cd "$(dirname "$0")/.."
version=${VERSION:-$(sed -n 's/^VERSION := //p' Makefile)}
[ -n "$version" ] || { echo "could not read the version" >&2; exit 1; }
release_dir=${RELEASE_DIR:-"Release"}
mkdir -p "$release_dir"
release_dir=$(CDPATH= cd -P -- "$release_dir" && pwd)
arch=$(GOOS=linux go env GOARCH)
name="tickr-$version-linux-$arch"
archive="$name.tar.gz"

if [ -e "$release_dir/$archive" ] || [ -e "$release_dir/$name" ]; then
  echo "$release_dir/$name already exists. Bump the version or remove it yourself; nothing was changed." >&2
  exit 1
fi

go vet ./...
go test ./... -count=1
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/$name"
CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "-s -w -X main.version=$version -X main.releaseDir=$release_dir" -o "$stage/$name/tickr" ./cmd/tickr
[ "$("$stage/$name/tickr" --version)" = "tickr $version" ] || { echo "built binary reports the wrong version" >&2; exit 1; }
cp README.md CHANGELOG.md LICENSE THIRD_PARTY_LICENSES.txt scripts/install.sh scripts/uninstall.sh "$stage/$name/"
chmod 755 "$stage/$name/tickr" "$stage/$name/install.sh" "$stage/$name/uninstall.sh"
chmod 644 "$stage/$name/README.md" "$stage/$name/CHANGELOG.md" "$stage/$name/LICENSE" "$stage/$name/THIRD_PARTY_LICENSES.txt"

(cd "$stage" && tar --owner=0 --group=0 --numeric-owner -czf "$archive" "$name")
mv "$stage/$archive" "$release_dir/$archive"
mv "$stage/$name" "$release_dir/$name"
(cd "$release_dir" && sha256sum "$archive" > "$archive.sha256")
echo "Folder:  $release_dir/$name"
echo "Archive: $release_dir/$archive"

# Keep this release and the 4 before it (5 in total). Only files named exactly
# tickr-x.y.z-linux-<arch>[.tar.gz[.sha256]] are touched.
keep=${KEEP_RELEASES:-5}
ls -1 "$release_dir" | sed -n 's/^tickr-\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)-linux-[a-z0-9]*\.tar\.gz$/\1/p' | sort -urV | tail -n +"$((keep + 1))" |
while read -r old; do
  # Each name must match exactly, so e.g. "tickr-0.1.0-linux-amd64-backup"
  # is left alone.
  old_re=$(printf '%s' "$old" | sed 's/\./\\./g')
  for f in "$release_dir/tickr-$old-linux-"*; do
    base=$(basename -- "$f")
    if printf '%s\n' "$base" | grep -Eq "^tickr-$old_re-linux-[a-z0-9]+(\.tar\.gz(\.sha256)?)?\$"; then
      rm -rf -- "$f"
    fi
  done
  echo "Removed old release $old"
done
