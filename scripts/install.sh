#!/bin/sh
set -eu

repo=chapmanjacobd/how
os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) printf 'Unsupported architecture: %s\n' "$arch" >&2; exit 1 ;;
esac
case "$os" in
  linux|darwin) suffix="_${os}_${arch}.tar.gz" ;;
  *) printf 'Unsupported operating system: %s\n' "$os" >&2; exit 1 ;;
esac

release_json=$(curl --fail --silent --show-error --location \
  -H 'Accept: application/vnd.github+json' \
  "https://api.github.com/repos/$repo/releases/latest")
asset_name=$(printf '%s' "$release_json" | jq -er --arg suffix "$suffix" '
  [.assets[] | select(.name | endswith($suffix)) | .name][0]
')
asset_url=$(printf '%s' "$release_json" | jq -er --arg suffix "$suffix" '
  [.assets[] | select(.name | endswith($suffix)) | .browser_download_url][0]
')
tmpdir=$(mktemp -d)
cleanup() {
  rm -rf "$tmpdir"
}
trap cleanup 0
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 131' QUIT
trap 'exit 143' TERM
archive="$tmpdir/$asset_name"
curl --fail --silent --show-error --location "$asset_url" --output "$archive"
tar -xzf "$archive" -C "$tmpdir"
install -d "$HOME/.local/bin"
install -m 755 "$tmpdir/${asset_name%.tar.gz}" "$HOME/.local/bin/how"
