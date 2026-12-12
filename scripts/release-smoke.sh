#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
  printf 'usage: %s DIST_DIR\n' "$0" >&2
  exit 2
fi

dist_dir=$1
version=${VERSION:?VERSION must be set}

case "$(uname -s)" in
  Linux) release_os=linux ;;
  Darwin) release_os=darwin ;;
  *)
    printf 'Unsupported operating system: %s\n' "$(uname -s)" >&2
    exit 1
    ;;
esac

runner_arch=$(printf '%s' "${RUNNER_ARCH:-$(uname -m)}" | tr '[:upper:]' '[:lower:]')
case "$runner_arch" in
  x64|x86_64|amd64) runner_arch=amd64 ;;
  arm64|aarch64) runner_arch=arm64 ;;
  *)
    printf 'Unsupported architecture: %s\n' "$runner_arch" >&2
    exit 1
    ;;
esac

case "$runner_arch" in
  amd64) other_arch=arm64 ;;
  arm64) other_arch=amd64 ;;
esac

smoke_base=${RUNNER_TEMP:-"$PWD"}
smoke_base=$(cd "$smoke_base" && pwd)
smoke_root=$(mktemp -d "$smoke_base/how-release-smoke.XXXXXX")
cleanup() {
  rm -rf "$smoke_root"
}
trap cleanup EXIT HUP INT TERM

validate_archive() {
  archive=$1
  archive_arch=$2
  binary="how_${version}_${release_os}_${archive_arch}"

  test -f "$archive"
  entries=$(tar -tzf "$archive")
  expected_entries=$(printf '%s\n' "$binary" LICENSE NOTICE README.md | LC_ALL=C sort)
  actual_entries=$(printf '%s\n' "$entries" | LC_ALL=C sort)
  if [ "$actual_entries" != "$expected_entries" ]; then
    printf 'Unexpected contents in %s:\n%s\n' "$archive" "$entries" >&2
    exit 1
  fi

  extract_dir="$smoke_root/archive-$archive_arch"
  mkdir -p "$extract_dir"
  tar -xzf "$archive" -C "$extract_dir"
  test -s "$extract_dir/$binary"
  for file in LICENSE NOTICE README.md; do
    test -f "$extract_dir/$file"
  done
}

matching_archive="$dist_dir/how_${version}_${release_os}_${runner_arch}.tar.gz"
other_archive="$dist_dir/how_${version}_${release_os}_${other_arch}.tar.gz"
validate_archive "$matching_archive" "$runner_arch"
validate_archive "$other_archive" "$other_arch"

xdg_root="$smoke_root/xdg"
export HOME="$smoke_root/home"
export XDG_CONFIG_HOME="$xdg_root/config"
export XDG_DATA_HOME="$xdg_root/data"
export XDG_CACHE_HOME="$xdg_root/cache"
export XDG_STATE_HOME="$xdg_root/state"
mkdir -p "$HOME" "$XDG_CONFIG_HOME" "$XDG_DATA_HOME" "$XDG_CACHE_HOME" "$XDG_STATE_HOME"

binary_path="$smoke_root/archive-$runner_arch/how_${version}_${release_os}_${runner_arch}"
version_output=$("$binary_path" --version)
if [ "$version_output" != "how $version" ]; then
  printf 'Unexpected --version output: %s\n' "$version_output" >&2
  exit 1
fi

doctor_output=$("$binary_path" doctor)
printf '%s\n' "$doctor_output"
for expected in \
  "config:        $XDG_CONFIG_HOME/how/config.toml" \
  "data:          $XDG_DATA_HOME/how" \
  "cache:         $XDG_CACHE_HOME/how"; do
  if ! printf '%s\n' "$doctor_output" | grep -Fqx "$expected"; then
    printf 'doctor output is missing %s:\n%s\n' "$expected" "$doctor_output" >&2
    exit 1
  fi
done

printf 'Validated %s archive on %s/%s and structurally checked %s archive.\n' \
  "$matching_archive" "$release_os" "$runner_arch" "$other_archive"
