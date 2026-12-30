#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
sha256sum --quiet -c SHA256SUMS
work=$(mktemp -d "$PWD/.repack.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
tar -xOf pair-image.tar "$(cat source/layer-path.txt)" >"$work/runtime.tar"
cp source/Dockerfile "$work/"
docker build --network=none --platform linux/amd64 -t local/nvidia-pair:2.7.0-rc.1 "$work"
