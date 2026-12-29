NVIDIA PAIR (Strata) for Omarchy / Arch Linux x86-64
Community build, unsigned. Desktop 1.2.2, PAIR services 2.25.4, Electron 42.10.0.
Source https://github.com/NVIDIA/Personal-AI-Router/pull/231
Pinned merge 774b52fa9a371469594a060c3b8570c3b4ed8e6d.
AutoPause 2 custom desktop and helper. Original Linux services from that snapshot.
Upgrade Icarus to the full 1.9.0 auto-pause Docker build first. The WebUI alone
cannot stop routing. Keep existing pairings. No additional open ports needed.
Quit from the tray before upgrading. The installer backs up the previous
app directory and leaves your PAIR profile, models and Strata install alone.
To roll back, disable auto-pause and wait for resume, quit, move the new app
directory aside and move the printed previous directory back to its location.

In Settings > Service > Engine auto-pause or the tray, enable desktop activity
and/or GPU usage. Both are off by default. Leave the GUI running. The TUI
does not run the monitor. Default idle delay is five minutes. Try one minute
first. Use the PC, watch Icarus skip Poppy for new requests, then leave the PC
idle and check that the previously running managed engines return.
Icarus must confirm the pause and current jobs drain before shutdown. External
engines are skipped. Avoid direct inference clients bypassing PAIR.
Wayland requires ext_idle_notifier_v1. NVIDIA GPU detection uses nvidia-smi
pmon per-process utilization, not VRAM allocation. Unsupported counters can
leave GPU detection unavailable. Detached engines can look like other apps.
Check the status on Poppy. Use desktop activity alone if needed.

The local installer and launcher are custom. No Docker or system Electron needed.

Quit other PAIR instances first. Existing PAIR configuration may be shared. Back
it up privately while stopped if switching versions. Extract this archive.
From the extracted PAIR-Omarchy directory as the logged-in user run
  bash install.sh --launch
To install without opening, omit --launch. Use bash install.sh --verify to
check extracted files only. No sudo. Search your app menu for NVIDIA PAIR
(Strata). Installation does not start a system daemon or edit Hyprland.
Runs on native Wayland when available. XWayland fallback if the window is blank
  ~/.local/opt/nvpair-strata-774b52f/start-pair --x11
For the optional terminal UI, quit the GUI and use start-pair --tui instead.
PAIR may register ~/.local/bin/nvpair for its TUI. Use only one instance.
If the menu launch fails, run start-pair in a terminal to see the error.
The installer checks shared libraries. A working desktop session, GTK,
NSS, graphics drivers and Chromium sandbox support are required.
Keep the sandbox enabled. The package does not set privileged file modes.

Strata, NVIDIA drivers and models are separate. Use the Linux CLI from
https://github.com/Niko1221/Strata/releases as the same desktop user.
Check ~/.local/bin/strata --version. This PR also reads Strata's active
component record. A newer Strata CLI may change its arguments. Avoid
Windows model paths. Use Poppy's own model and memory settings.

For first-time setup only, open PAIR on Poppy. Use Icarus on your private LAN
http://192.168.2.4:17840/ > Add node > Poppy's LAN IPv4 address > Invite.
Confirm the request and PIN in PAIR on Poppy. Confirm Paired in Icarus and
open its gear. Once Strata is ready, test a model from Chat and verify the
serving node. Pairing is independent of model installation. If discovery
fails, check private LAN mDNS and PAIR's TCP service block 14318-14323
between trusted peers. Do not expose ports to the Internet. No gateway
credentials or model files are included.

To uninstall quit PAIR from the tray and remove only the installed directory
~/.local/opt/nvpair-strata-774b52f and the user applications entry
nvpair-strata.desktop under ~/.local/share/applications or XDG_DATA_HOME.
Keep settings and trust data private. If PAIR created a terminal wrapper
in ~/.local/bin/nvpair, check its target before removing it.
