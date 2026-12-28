#!/bin/sh
set -eu
cd "$(dirname "$0")"
if [ ! -x ./dist/podarr-darwin-arm64 ]; then
  mkdir -p dist
  go build -o ./dist/podarr-darwin-arm64 .
fi
exec ./dist/podarr-darwin-arm64
