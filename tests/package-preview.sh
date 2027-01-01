#!/usr/bin/env bash
# Disposable CI build. Never pushes, updates, installs or tags a release.
set -euo pipefail
root=$PWD
mkdir -p work/packages/{bin,assets}
cd work/packages
ln -s "$root" src
fetch() {
  gh release download "$1" -R pyrater/PAIR-Strata -p "$2" -D assets
  echo "$3  assets/$2" | sha256sum -c -
}
compile() {
  (cd "$1"; GOOS="$2" CGO_ENABLED=0 GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$root/work/packages/bin/$3" .)
}
if [[ "$1" == desktop ]];then
 fetch v2.4.1 PAIR-Strata-Omarchy-x86_64-2.4.1.zip 61a7ffde5faee090da4ff1f13b3f6de71d1173370855272e68d1e10a9a84dc56
 fetch v2.4.1 PAIR-Strata-Windows-x64-2.4.1.zip 13efd2487d8c2d85545b560b54f3d013b3e5b765ff631f30d4375b6d45314dfc
 fetch windows-v2.7.0 PAIR-Strata-Windows-x64-2.7.0.zip 09c68c468475ef8047f91f42f4c8fc8967c89aa2f6a03f414abc6f4ffda74cb3
 unset GH_TOKEN
 unzip -q 'assets/PAIR-Strata-Windows-x64-2.4.1.zip' -d win
 unzip -q 'assets/PAIR-Strata-Omarchy-x86_64-2.4.1.zip' -d lin
 npm install --ignore-scripts typescript@5.9.3
 for os in linux windows; do
   ext='';if [[ $os == windows ]];then ext=.exe;fi
   for s in nvpair-engine-manager nvpair-node-info nvpair-node-scanner nvpair-proxy nvpair-ui-broker; do
     compile "src/work/unraid/services/$s" "$os" "$s$ext"
   done
   compile src/work/unraid/services/worker-link "$os" "pair-worker-link$ext"
 done
 compile src/windows/probe windows pair-gpu-sample.exe
 compile src/windows/prelogin windows pair-prelogin.exe
 # Reuse the exact reviewed release helper, including its original Go VCS metadata.
 unzip -p assets/PAIR-Strata-Windows-x64-2.7.0.zip PAIR-Strata/resources/pair-install.exe >bin/pair-install.exe
 echo "17182001b0ad368a2d880650219e83434672d85fec73bd0274790ed8fe9c1c5f  bin/pair-install.exe" | sha256sum -c -
 python3 src/dual/package.py
 node src/dual/update-package-test.cjs
else
 fetch v2.6.6 NVIDIA-PAIR-Unraid-Full-2.6.6.zip 3f7a411db2fa99ee8d8a8ee082ca6e7a8f2d3d9e74c2adccc307ac5ea917eb28
 unset GH_TOKEN
 cp -r src/unraid .
 cp src/tests/UPGRADE.txt unraid/
 cp src/tests/TASKS.md unraid/
 unzip -p assets/NVIDIA-PAIR-Unraid-Full-2.6.6.zip NVIDIA-PAIR/pair-image.tar >unraid/pair-image.tar
 for s in nvpair-engine-manager nvpair-node-info nvpair-node-scanner nvpair-proxy nvpair-ui-broker;do
   compile "src/work/unraid/services/$s" linux "$s"
 done
 compile src/work/unraid/gateway linux pair-core
 python3 src/tests/preview-image.py
 cd unraid
 sha256sum --quiet -c SHA256SUMS
 docker load -i pair-image.tar
 image=local/nvidia-pair:2.8.6
 test "$(docker run --rm --network none "$image" --version)" = 2.8.6
 mkdir -p testpair/data
 sudo chown 17840:100 testpair/data
 opts=(--network host --init --read-only --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /tmp:rw,nosuid,nodev,mode=1777 -v "$PWD/testpair:/pair:rw" -e PAIR_GATEWAY_BIND=127.0.0.1:17840)
 for unified in 0 1;do
  flags=()
  if [[ $unified == 0 ]];then flags=(-e PAIR_UNIFIED=0 -e PAIR_BUFFER_CHAT=0);fi
  cid=$(docker run -d "${opts[@]}" "${flags[@]}" "$image")
  for setting in PAIR_UNIFIED PAIR_BUFFER_CHAT;do
    docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$cid" | grep -Fx "$setting=$unified"
  done
  trap 'docker logs --tail 25 "$cid" 2>&1 | grep -Ei "error|failed|fatal" || true;docker rm -f "$cid" >/dev/null' EXIT
  for f in index.html app.js style.css;do
    route=$f
    if [[ $f == index.html ]];then route='';fi
    curl --fail --silent --show-error --retry 10 --retry-delay 1 --retry-connrefused --max-time 5 "http://127.0.0.1:17840/$route" -o received
    cmp "webui/$f" received
  done
  curl -fsS --retry 15 --retry-delay 1 http://127.0.0.1:17840/healthz | grep '"ready":true'
  if [[ $unified == 1 ]]; then curl -fsS --retry 15 --retry-connrefused --retry-delay 1 --max-time 5 http://127.0.0.1:18081/_pair/basalt-ready | grep pair-basalt-v1; fi
  docker rm -f "$cid" >/dev/null
  trap - EXIT
 done
fi
