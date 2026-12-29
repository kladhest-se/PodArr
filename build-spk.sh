#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p dist
tmp=$(mktemp -d)
trap 'rm -f "$tmp/podarr"; rmdir "$tmp"' EXIT
for script in synology/scripts/*; do sh -n "$script"; done
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$tmp/podarr" .
name=PodArr-0.1-0080-broadwellnk.spk
python3 synology/build.py "$tmp" "dist/$name"
cp "$tmp/podarr" dist/podarr-linux-amd64
cd dist
shasum -a 256 "$name" > "$name.sha256"
shasum -a 256 -c "$name.sha256"
