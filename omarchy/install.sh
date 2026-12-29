#!/bin/bash
set -euo pipefail
cd -- "$(dirname -- "$0")"
[[ $(uname -sm) == 'Linux x86_64' ]] || { echo 'Requires x86-64 Linux.';exit 1; }
(( EUID != 0 )) || { echo 'Run as the desktop user without sudo.'; exit 1; }
case "${1:-}" in ''|--launch|--verify);; *)echo 'Use --launch or --verify';exit 1;;esac
sha256sum --quiet -c SHA256SUMS
echo "PAIR archive checksums OK"
[[ ${1:-} != --verify ]] || exit 0
base="$HOME/.local/opt"
dest="$base/nvpair-strata-774b52f"
apps="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
entry="$apps/nvpair-strata.desktop"
mkdir -p "$base" "$apps"
if [[ -L $dest || ( -e $dest && ( ! -f $dest/nvpair || ! -f $dest/resources/app.asar || ! -f $dest/start-pair ) ) ]];then
 echo "Unrecognized installation at $dest. Left untouched.";exit 1
fi
if [[ -L $entry || ( -e $entry && ! -f $entry ) ]] || { [[ -f $entry ]] && ! grep -qx 'X-PAIR-Strata=774b52f' "$entry"; };then echo "Existing launcher at $entry. Left untouched.";exit 1;fi
for exe in /proc/[0-9]*/exe; do
 target=$(readlink "$exe" 2>/dev/null || true)
 if [[ "$target" == "$dest/"* ]];then echo "Quit PAIR from the tray first, then retry.";exit 1;fi
done
work=$(mktemp -d "$base/.pair-install.XXXXXXXX")
cp -a PAIR/. "$work/"
chmod 755 "$work"/{start-pair,nvpair,chrome-sandbox,chrome_crashpad_handler} "$work"/resources/pair-worker-link "$work"/resources/cli-bin/{nvpair-*,inference-dispatcher} "$work"/resources/scripts/*
missing=$(ldd "$work/nvpair" |grep 'not found' || true)
if [[ -n "$missing" ]];then printf 'Missing runtime libraries\n%s\n' "$missing";exit 1;fi
backup=""
if [[ -d $dest ]];then
 backup=$(mktemp -d "$base/nvpair-backup.XXXXXXXX")
 mv -T "$dest" "$backup/previous"
 echo "Previous app saved at $backup/previous"
fi
if ! mv -T "$work" "$dest";then
 if [[ -n $backup ]];then mv -T "$backup/previous" "$dest";fi
 exit 1
fi
temp=$(mktemp "$apps/.pair-entry.XXXXXXXX")
cat >"$temp" <<ENTRY
[Desktop Entry]
Type=Application
Name=NVIDIA PAIR (Strata)
Comment=Personal AI Router desktop worker
Exec="$dest/start-pair"
Icon=$dest/nvpair.png
Terminal=false
Categories=Utility;
Keywords=PAIR;NVIDIA;Strata;AI;
X-PAIR-Strata=774b52f
Actions=X11;TerminalUI;

[Desktop Action X11]
Name=Launch using XWayland
Exec="$dest/start-pair" --x11

[Desktop Action TerminalUI]
Name=Open terminal interface
Exec=xdg-terminal-exec "$dest/start-pair" --tui
ENTRY
chmod 644 "$temp"
mv -fT "$temp" "$entry"
if command -v update-desktop-database >/dev/null;then update-desktop-database "$apps" || true;fi
echo "Installed NVIDIA PAIR (Strata) in $dest"
if [[ ! -x "$HOME/.local/bin/strata" ]];then echo 'Strata CLI not found at ~/.local/bin/strata. Install Strata separately if needed.';fi
if [[ ${1:-} == --launch ]];then
 mkdir -p "${XDG_STATE_HOME:-$HOME/.local/state}/nvpair-strata"
 log="${XDG_STATE_HOME:-$HOME/.local/state}/nvpair-strata/launch.log"
 echo "Starting PAIR. Startup log at $log"
 (umask 077; nohup "$dest/start-pair" >"$log" 2>&1 </dev/null &)
fi
