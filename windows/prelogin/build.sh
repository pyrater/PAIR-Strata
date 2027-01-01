#!/usr/bin/env bash
# Build the opt-in pre-login worker for Windows x64.
#
# Cross-compiles from any host with a Go toolchain; the module uses no cgo, so
# no Windows SDK is required. Override GOOS/GOARCH/VERSION as needed.
set -euo pipefail
cd "$(dirname "$0")"

export GOOS="${GOOS:-windows}"
export GOARCH="${GOARCH:-amd64}"
VERSION="${VERSION:-dev}"

go build -trimpath -ldflags "-s -w -X main.Version=${VERSION}" -o pair-prelogin.exe .
echo "built pair-prelogin.exe (${GOOS}/${GOARCH}, version ${VERSION})"