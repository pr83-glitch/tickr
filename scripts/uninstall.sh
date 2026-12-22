#!/bin/sh
# Uninstaller: runs the tickr executable shipped beside this script.
# Extra options are passed on, e.g. ./uninstall.sh --yes
set -eu
script_dir=$(CDPATH= cd -P -- "$(dirname -- "$0")" && pwd)
exe="$script_dir/tickr"
# Run from the source folder (scripts/): build bin/tickr fresh and use it.
if [ ! -x "$exe" ] && [ -f "$script_dir/../go.mod" ] && [ -d "$script_dir/../cmd/tickr" ]; then
  printf '%s\n' 'Building tickr from source (make build)...'
  make -s -C "$script_dir/.." build
  exe="$script_dir/../bin/tickr"
fi
if [ ! -x "$exe" ]; then
  printf '%s\n' 'The tickr executable is missing here. Run your installed tickr --uninstall instead.' >&2
  exit 1
fi
exec "$exe" --uninstall "$@"
