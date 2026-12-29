#!/usr/bin/bash
set -euo pipefail
umask 077
archive=$1
digest=$2
pid=$3
dir=$(dirname -- "$archive")
exec >"$dir/install.log" 2>&1
[[ $pid =~ ^[0-9]+$ && $digest =~ ^[0-9a-f]{64}$ && $EUID -ne 0 ]]
for ((i=0;i<120;i++)); do
 [[ -e /proc/$pid/exe ]] || break
 sleep 0.5
done
[[ ! -e /proc/$pid/exe ]] || exit 1
[[ $(sha256sum < "$archive" | cut -d' ' -f1) == "$digest" ]] || { echo "Checksum mismatch"; exit 1; }
work=$(mktemp -d "$dir/extract.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
if [[ -x /usr/bin/bsdtar ]]; then
 /usr/bin/bsdtar -xf "$archive" -C "$work"
else
 /usr/bin/unzip -qo "$archive" -d "$work"
fi
/usr/bin/bash "$work/PAIR-Omarchy/install.sh" --launch
rm -f -- "$archive"
