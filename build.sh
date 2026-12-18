#!/usr/bin/env bash
# Builds the plugin bundle dist/chatops-<version>.tar.gz for upload in the System Console.
set -euo pipefail
cd "$(dirname "$0")"

version=$(sed -n 's/^  "version": *"\([^"]*\)".*/\1/p' plugin.json)
[ -n "$version" ] || { echo "no version in plugin.json" >&2; exit 1; }

rm -rf server/dist dist
for arch in amd64 arm64; do
	CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags="-s -w" \
		-o "server/dist/plugin-linux-$arch" ./server
done

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/chatops/server"
cp plugin.json LICENSE NOTICE "$stage/chatops/"
cp -r server/dist "$stage/chatops/server/"
mkdir -p dist
# Without these, macOS tar adds ._* AppleDouble entries that Mattermost rejects as a second top-level dir.
COPYFILE_DISABLE=1 tar --no-xattrs -C "$stage" -czf "dist/chatops-$version.tar.gz" chatops
echo "dist/chatops-$version.tar.gz"
