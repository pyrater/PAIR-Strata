#!/usr/bin/env bash
# Regression checks for the pre-login worker and its sibling Windows modules.
# Runs vet + tests for prelogin, probe and installer, then cross-builds the
# Windows binaries. Requires a Go toolchain on PATH.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/../.." && pwd)"

cd "$here"
go vet ./...
go test -count=2 ./...

cd "$root/windows/probe"
go vet ./...
go test -count=2 ./...

cd "$root/windows/installer"
go vet ./...
go test -count=2 ./...

cd "$here"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.Version=${VERSION:-dev}" -o pair-prelogin.exe .
cd "$root/windows/probe"
GOOS=windows GOARCH=amd64 go build -trimpath -o "$here/pair-gpu-sample.exe" .
cd "$root/windows/installer"
GOOS=windows GOARCH=amd64 go build -trimpath -o "$here/pair-installer.exe" .

echo "prelogin checks: ok"