PAIR Strata for Omarchy 2.8.8 • unsigned community build for Linux x86-64

See BASALT.md for optional setup, Best Performance routing and the automatic benchmark.
Compatible with the Icarus 2.8.6 gateway.

To opt in, open Engine auto-pause in the desktop tray and enable Follow display power.
An awake display drains jobs and pauses managed engines. When the display sleeps,
PAIR restores the engines it paused without waiting for the idle timer. This mode
replaces the GPU, VRAM and input rules while enabled. Manual stops stay off.
Keep the computer awake. Screen lock and monitor buttons may leave the OS display on.

NVIDIA desktop base 1.2.2, PAIR services 2.25.4, Electron 42.10.0
Based on https://github.com/NVIDIA/Personal-AI-Router/pull/231
Pinned merge 774b52fa9a371469594a060c3b8570c3b4ed8e6d.

Use the full Icarus 1.9.0 gateway for coordinated pause. No gateway upgrade
is needed if it is already installed. Quit from the tray before upgrading.
The user installer checks package hashes and backs up the previous app.
It preserves the PAIR profile, models, cluster keys and Strata installation.
For rollback, turn off pause, wait for resume, quit PAIR, move the new app
aside, then restore the previous directory to the original path.

Private GitHub updates
Install GitHub CLI with sudo pacman -S --needed github-cli. As the same user
who runs PAIR, run gh auth login --hostname github.com --web and sign in
with read access to pyrater/PAIR-Strata. Check gh repo view pyrater/PAIR-Strata.
GitHub CLI owns credentials. Do not share your password, token or login code.
Settings > Service checks on startup, every six hours, and on demand.
The Omarchy channel accepts stable omarchy-vX.Y.Z tags with the matching
PAIR-Strata-Omarchy-x86_64-X.Y.Z.zip. It checks the GitHub asset SHA-256.
Only give repository write access to trusted maintainers. This is an unsigned
community build. Download and choose Restart & install in the same session
when jobs have finished. Requires the default install path, bsdtar or unzip,
and space for the archive, staging and backup. Check update-*/install.log
in the user profile if a restart fails. Launch start-pair again if needed.

Settings > Service > Engine auto-pause and the tray control the same settings.
Keep the GUI running. The terminal UI does not run the monitor. On a fresh
install GPU and VRAM triggers are on.
Choose external VRAM (256 MiB per process by default), external GPU activity
(10 percent), desktop activity or manual pause. Any enabled trigger can pause.
The default idle delay before restore is five minutes. Manual pause persists
until unchecked. All enabled triggers must be quiet for automatic resume.
PAIR waits for Icarus to block routing and for active PAIR jobs to drain
before stopping managed engines. Direct clients bypass the gateway.

The NVIDIA monitor samples every two seconds when possible. It uses pmon
per-process framebuffer memory and GPU SM utilization. The VRAM fallback
queries compute processes only. Driver support varies. Unavailable measurements
cannot trigger a pause. The monitor excludes identifiable PAIR descendants.
Detached processes can be misclassified. Short spikes can be missed. Tune
thresholds above normal desktop usage. Wayland requires ext_idle_notifier_v1.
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

2.3.1 pause verification
After Icarus blocks routing, the GUI checks local engines, including those
waiting for a model, and verifies OFF before publishing Paused. External
engines keep the worker draining. A re-adopted Strata instance is eligible
only when enabled with preset pair and matching configured and live ports.
The latest status is in idle-status.json next to idle-engines.json. Engine
status comes from PAIR. It does not measure VRAM release directly.

2.3.2 defaults
New installs and profiles matching the old factory settings (all triggers
off, 25%, 512 MiB, five minutes, no pending restores) enable external GPU
at 10% and VRAM at 256 MiB per process. Keyboard and mouse remain off.
The old format cannot distinguish an intentional factory-equivalent opt-out.
Custom profiles and opt-outs saved from 2.3.2 onward are preserved.

2.4.0 • Coordinated pause
Update Icarus first. Its node card counts down only after external use stops.
In the local tray, Engine auto-pause > GPU processes and exclusions shows
process readings. Choose a process and confirm its exact executable path
to exclude it. Remove an exclusion from the same menu. An exclusion covers
every application using that executable, so avoid generic Python interpreters.
On Windows only, JoeGaming defaults to the Steam webwallpaper64.exe path.
Other PCs have no default manual exclusions. Process names stay on the PC.

Two consecutive high GPU samples trigger or reset a pause. VRAM acts on
one sample. A restart while auto-paused requires a new quiet period. Missing
enabled GPU/VRAM readings hold an existing pause. Disable an unsupported
trigger or use Turn off and resume engines if needed. Manual pauses have no
deadline. The Icarus lease is separate and expires after 180s without renewal.
Detached worker attribution uses runtime records, listener ports and process
relationships. An unrecognized worker may still count as external. This
is a new implementation based on the two reported local hotfixes. It is
not a recovered copy of the binaries. Verify with your GPU and driver.


2.4.1 • Resume and node speeds
Update the gateway first. Resume now restores the engines PAIR suspended.
Enabling managed Strata while paused also clears the old countdown. Existing
auto-pause preferences stay active. New activity can pause a worker immediately
under the normal thresholds. Icarus waits for Strata health before routing.
Each worker shows separate mean prefill and decode rates from its last 20
timed completions through Icarus since gateway startup. Missing rates are
excluded. No prompt or completion text is stored in the averages.
