#!/bin/sh
# Offline installer: runs the tickr executable shipped beside this script.
# Extra options are passed on, e.g. ./install.sh --bin-dir ~/bin --yes
set -eu
script_dir=$(CDPATH= cd -P -- "$(dirname -- "$0")" && pwd)
exe="$script_dir/tickr"
# Run from the source folder (scripts/): build bin/tickr fresh if Go is
# installed, otherwise use the newest ready-built release in Release/.
if [ ! -x "$exe" ] && [ -f "$script_dir/../go.mod" ] && [ -d "$script_dir/../cmd/tickr" ]; then
  src=$(CDPATH= cd -P -- "$script_dir/.." && pwd)
  if command -v go >/dev/null 2>&1; then
    printf '%s\n' 'Building tickr from source (make build)...'
    make -s -C "$src" build
    exe="$src/bin/tickr"
  else
    case $(uname -m) in
      x86_64 | amd64) arch='(x64|amd64)' ;;
      aarch64 | arm64) arch=arm64 ;;
      *) arch=$(uname -m) ;;
    esac
    newest=$(ls -1 "$src/Release" 2>/dev/null |
      grep -E "^tickr-[0-9]+\.[0-9]+\.[0-9]+-linux-$arch\$" | sort -V | tail -n 1 || true)
    if [ -n "$newest" ] && [ -x "$src/Release/$newest/tickr" ]; then
      printf '%s\n' "Go is not installed here, so using the ready-built $newest."
      exe="$src/Release/$newest/tickr"
    else
      printf '%s\n' 'Go is not installed, and no ready-built release for this computer was found in Release/.' \
        'Install Go to build from source, or copy a release folder here and run its install.sh.' >&2
      exit 1
    fi
  fi
fi
if [ ! -x "$exe" ]; then
  printf '%s\n' 'The tickr executable is missing. Unpack the complete release first.' >&2
  exit 1
fi
exec "$exe" --install "$@"
