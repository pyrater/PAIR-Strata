#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
case ${1:-} in windows|omarchy|unraid) platform=$1;; *) echo 'Usage: bash prepare.sh windows|omarchy|unraid'; exit 2;; esac
dest="work/$platform"
mkdir -p work
mkdir "$dest" || { echo "Move $dest aside before preparing again."; exit 1; }
cp -a upstream/. "$dest/"
cp -a worker-link "$dest/services/"
patch --fuzz=0 -p1 -d "$dest/services/nvpair-ui-broker" < tests/ollama-coexist.patch
patch --fuzz=0 -p1 -d "$dest/services/nvpair-proxy" < unraid/source/worker.patch
patch --fuzz=0 -p1 -d "$dest/services/nvpair-proxy" < unraid/source/tasks.patch
cp unraid/source/gateway/task_types.go "$dest/services/nvpair-proxy/"
cp tests/route_integration_test.go "$dest/services/nvpair-proxy/"
if [[ $platform == unraid ]]; then
  cp -a unraid/source/gateway "$dest/"
  cp -a unraid/webui "$dest/"
else
  cp -a "$platform/desktop/." "$dest/desktop/"
  cp "$platform"/*.cjs "$dest/"
fi
