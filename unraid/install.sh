#!/bin/bash
# Icarus | PAIR Core complete package
set -euo pipefail
cd "$(dirname "$0")"
root=/mnt/user/dockers/nvidia-pair
old=/mnt/user/dockers/pair-core
template=/boot/config/plugins/dockerMan/templates-user/my-pair-core.xml
image=local/nvidia-pair:2.7.0-rc.1
use_local=0
if [[ ${1:-} == --use-local ]]; then use_local=1; shift; fi
mode=${1:---install}
fail(){ echo "STOP: $*" >&2; exit 1; }
case "$mode" in --upgrade|--migrate|--install|--verify|--refresh-ui) ;; *) fail 'Use --upgrade, --migrate, --install, --verify or --refresh-ui';; esac
sha256sum --quiet -c SHA256SUMS
echo 'Package checksums OK.'
if [[ $mode == --verify ]]; then exit 0; fi
[[ $EUID == 0 && -d /mnt/user && -d /boot/config/plugins/dockerMan ]] || fail 'Run as root on Unraid with array started.'
for path in "$root" "$old" "$root/data" "$root/webui"; do [[ ! -L $path ]] || fail "Refusing symlink $path"; done
case "$PWD/" in "$root/"*|"$old/"*) fail 'Extract outside the live appdata folders.';; esac
docker info >/dev/null
exists=0
if docker inspect --type container pair-core >/dev/null 2>&1; then exists=1; fi
if [[ $mode == --upgrade ]]; then
  [[ -s $root/data/api-key && ! -L $root/data/api-key ]] || fail 'Missing existing key. Check the nvidia-pair mapping.'
  if ((exists)); then
    active=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/pair"}}{{.Source}}{{end}}{{end}}' pair-core)
    [[ ${active%/} == "$root" ]] || fail "Existing /pair points to $active. Check mount."
    [[ $(docker inspect -f '{{.State.Running}}' pair-core) == false ]] || fail 'Stop pair-core first.'
  fi
elif [[ $mode == --migrate ]]; then
  [[ ! -e $root/data ]] || fail 'Destination data already exists. Inspect it first. For a reinstall use --install.'
  [[ -d $old && -s $old/api-key && ! -L $old/api-key ]] || fail "Original api-key missing at $old. Check the old mapping."
  if ((exists)); then
    active=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Source}}{{end}}{{end}}' pair-core)
    [[ ${active%/} == "$old" ]] || fail "Existing /data points to $active. Check mapping before migrating."
    [[ $(docker inspect -f '{{.State.Running}}' pair-core) == false ]] || fail 'Wait for jobs to finish, stop pair-core in the Docker tab and rerun.'
  fi
elif [[ $mode == --install && ! -s $root/data/api-key && -s $old/api-key ]]; then
  fail 'Old appdata found. Use --migrate or restore the previous nvidia-pair folder first.'
fi
if [[ $mode == --refresh-ui && ! -s $root/data/api-key ]]; then fail 'No existing 1.4 state. Use --install or --migrate.'; fi
if [[ $mode != --refresh-ui ]]; then
  if ((use_local == 0)); then docker load -i pair-image.tar; fi
  [[ $(docker run --rm --network none "$image" --version) == 2.7.0 ]] || fail "Image test failed"
fi
if [[ ! -d $root ]]; then install -d -m 0755 -o 0 -g 0 "$root"; fi
if [[ ! -d $root/webui ]]; then install -d -m 0755 -o 99 -g 100 "$root/webui"; fi
# Give only the service user access to secrets. Keep the UI editable by the NAS owner.
if [[ $mode == --migrate ]]; then
  temp=$(mktemp -d "$root/.migration.XXXXXXXX")
  echo "Copying private state to $temp"
  cp -a "$old/." "$temp/"
  cmp "$old/api-key" "$temp/api-key"
  if [[ -f $old/admin-key ]]; then cmp "$old/admin-key" "$temp/admin-key"; fi
  diff -qr --no-dereference "$old" "$temp" >/dev/null || fail "Copy verification failed. Original untouched. Check $temp."
  chown -hR 17840:100 "$temp"
  chmod 0700 "$temp"
  mv -T "$temp" "$root/data"
elif [[ ! -e $root/data ]]; then
  install -d -m 0700 -o 17840 -g 100 "$root/data"
elif [[ ! -d $root/data ]]; then
  fail 'data must be a directory'
elif [[ $mode != --refresh-ui && $(stat -c %u "$root/data") != 17840 ]]; then
  fail 'Restored data ownership differs. Restore with numeric ownership or follow README before continuing.'
fi
chmod 0700 "$root/data"
backup=''
for name in index.html app.js style.css; do
  target="$root/webui/$name"
  [[ ! -L $target ]] || fail "Refusing symlink $target"
  if [[ -e $target ]]; then
    [[ -f $target ]] || fail "$target is not a file"
    if cmp -s "webui/$name" "$target"; then continue; fi
    if [[ $mode == --install || ( $mode != --refresh-ui && $name == style.css ) ]]; then
      echo "Preserved existing $name"; continue
    fi
    if [[ -z $backup ]]; then backup=$(mktemp -d "$root/webui-backup.XXXXXXXX"); echo "Previous UI files saved in $backup"; fi
    cp -p "$target" "$backup/$name"
  fi
  new=$(mktemp "$root/webui/.update.XXXXXXXX")
  install -m 0644 -o 99 -g 100 "webui/$name" "$new"
  mv -fT "$new" "$target"
done
if [[ $mode == --refresh-ui ]]; then echo 'UI refreshed. Press Ctrl+F5.'; exit 0; fi
docker run --rm --network none --read-only --cap-drop ALL -v "$root:/pair:rw" "$image" --check-layout
if [[ ! -e $template ]]; then
  mkdir -p "$(dirname "$template")"
  cp my-pair-core.xml "$template"
  echo 'Registered pair-core in Docker > Add Container.'
else
  echo 'Kept existing Unraid template. Check the repository and mounts below.'
fi
if [[ $mode == --upgrade ]]; then
  echo "Edit pair-core in Docker, set Repository to $image and keep the existing /pair mount. Apply. Press Ctrl+F5."
  echo "Use the admin key for WebUI login. API clients keep their current key."
  exit 0
fi
echo "In Docker > Edit pair-core (or Add Container > pair-core), set:"
echo "Repository: $image    Network: Host"
echo "Remove the OLD /data and /webui path mappings only. Never delete the files."
echo "One read/write path: $root -> /pair"
echo 'WebUI: http://[IP]:17840/   Apply, then Ctrl+F5.'
echo 'Leave the old state folder in place until verification is complete.'
