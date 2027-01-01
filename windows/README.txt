PAIR Strata for Windows x64 2.9.0 • unsigned community build

See BASALT.md for optional setup, Best Performance routing and the automatic benchmark.
Compatible with the Icarus 2.8.6 gateway.

To opt in, open Engine auto-pause in the desktop tray and enable Follow display power.
An awake display drains jobs and pauses managed engines. When the display sleeps,
PAIR restores the engines it paused without waiting for the idle timer. This mode
replaces the GPU, VRAM and input rules while enabled. Manual stops stay off.
Keep the computer awake. Screen lock and monitor buttons may leave the OS display on.

NVIDIA PAIR desktop base 1.2.2 / services 2.25.4
Deploy the Icarus 1.9.0 gateway before using coordinated pause.

Private updates
Install GitHub CLI for Windows in the default location. Run gh auth login
as the same Windows user, select GitHub.com and authorize an account with
read access to pyrater/PAIR-Strata. Do not distribute passwords or tokens.
This is optional for inference. The Settings > Service card checks at startup,
every six hours and on demand. It offers published stable windows-vX.Y.Z
tags with the full PAIR-Strata-Windows-x64-X.Y.Z.zip asset and GitHub SHA-256.
Wait for jobs to finish before selecting Restart & install. Download and
install in the same session. Keep PAIR in its own writable folder with room
for a second copy. Each successful install leaves a .pair-update-*-backup
directory beside the application. If a swap fails, check the update-* folder
in the PAIR profile for the installer log. Roll back by quitting PAIR and
restoring the backup folder to the original path. The checksum checks file
integrity. Only trusted maintainers should have repository write access.

The Windows extension expects Icarus at 192.168.2.4 TCP 17830 (Strata proxy).
The API and WebUI stay on 17840. Use the existing cluster pairs and pins.
No admin keys, additional services or public ports are required. On Windows,
Test-NetConnection 192.168.2.4 -Port 17830 checks TCP reachability only.
Do not expose these ports to the internet.

Enable either or both triggers via the Windows tray icon > Engine auto-pause.
The desktop requests a pause over the existing mutually authenticated
PAIR connection. The proxy takes its worker ID from the pinned certificate.
It rejects new dispatches to that worker, including retries and Fixed routing.
Draining means existing work is finishing. A short job can finish between
screen updates. Paused means routing is blocked and does not guarantee
every process has freed its memory. Resuming keeps the worker excluded
while PAIR restores engines. Priorities do not change. The normal health,
discovery and model eligibility checks still apply after release.

If Icarus cannot acknowledge the pause, the desktop retries and does not
auto-stop the engines. During a normal pause the worker renews its state
about every 15 seconds. Icarus saves worker-pauses.json under its data
directory. Each entry expires 180 seconds after the last successful update
to recover from closed clients or lost connections. Expiry returns routing
to normal PAIR discovery. Direct requests, other gateways and applications
outside PAIR are not covered. If all eligible workers are paused, new
requests can fail with HTTP 502. There is no idle queue or wake-on-request.

Test with a one-minute idle delay and the keyboard or mouse trigger.
Start inference through Icarus, then use the worker PC. Observe Draining
or Paused on Overview. Send another prompt and confirm another eligible
worker answers. Leave the PC idle, allow for model startup and verify the
badge disappears. Restore your usual delay. The dashboard and updated
Windows Overview refresh roughly every five seconds.

Upgrade
1. Wait for work to finish and exit PAIR from the tray.
2. Back up your existing program folder. Keep user data in place. For a
   private backup, copy %LOCALAPPDATA%\Nvidia Corporation\Personal AI Router
   while PAIR is closed. That directory contains private pairing keys.
3. Extract the entire PAIR-Strata folder. Use your previous program path,
   such as C:\PAIR-Strata\PAIR.exe, to preserve shortcut and login paths.
   No need to reinstall Strata, move models, or change Icarus.
4. Launch PAIR.exe as the usual Windows user. Start your intended engines
   through PAIR, then right-click the PAIR tray icon > Engine auto-pause.
   External GPU and VRAM triggers are enabled by default.

Controls
Keyboard or mouse activity uses the current Windows session idle timer.
No keys, mouse positions or screen contents are collected. The first activity
check can stop engines immediately after enabling the option. Uncheck this
option if you use the PC to run local chats while typing.
GPU activity and dedicated VRAM can trigger independently. Every two seconds
the helper measures about 1.2 seconds of GPU activity and reads dedicated
bytes by process. It excludes system PIDs 0-4 and PAIR descendants it can
identify. Detached processes may look external. The busiest GPU engine across
outside processes and highest individual VRAM use across adapters are shown.
Two successive high GPU samples or one high VRAM sample start a pause.
Defaults are 10 percent and 256 MiB. Adjust thresholds above normal
desktop use. Short bursts can be missed and allocations cannot be predicted.
Missing counters show as unavailable and cannot trigger. Use Pause now for
manual control. Uncheck to release when other triggers permit.

Restore delay defaults to 5 minutes. Choices are 1, 5, 10, 15 or 30 minutes.
All enabled triggers must be quiet for automatic resume.
Leave PAIR running in the tray. The settings and restore list persist in
idle-engines.json in PAIR's user data directory. Disable and resume to
restore immediately. Keep paused engines off clears the pending restore list.
Turn off and resume before rolling back to your previous program folder.

Auto-pause waits for known local queued or running
PAIR jobs. Direct engine clients
and work not yet visible to PAIR could be interrupted. PAIR itself stays
online. File-backed and process-specific caches may behave differently.
Expect a cold model load after a restart. Engines that wait for model
selection may need a new request or manual model load. The worker remains visible while paused.

Quick check
Set Resume after to 1 minute. With a PAIR-managed engine running and no
jobs outstanding, enable keyboard or mouse activity and use the mouse.
Check the restore list in the tray and watch GPU memory in Task Manager.
After a minute without input, allow time for model loading and verify a
new prompt. To test GPU only, disable the input option and use a game.
Set the delay back to your preferred value after testing.

Build validation
TypeScript checked and compiled on Linux. Tested the controller with mocked
Windows activity and broker calls, and tested the process attribution logic
with synthetic samples. Windows hardware behavior needs testing. Source for
the extension is under resources/idle-source. Build the probe with Go for
windows/amd64 and compile the modified Electron sources in desktop
of the pinned source using electron-vite build. Put worker-link next to the upstream shared Go module and build it for windows/amd64. The worker-link endpoint defaults to Icarus.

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

Pre-login worker (opt-in)
An optional backend serves PAIR before any interactive session exists. It
starts at boot, waits for the network, takes single ownership of the broker
and serves Icarus requests, then hands off safely to the desktop when a user
logs in. It is opt-in: nothing runs until you enable it.

Register once with pair-prelogin install as the paired desktop account.
Then use the desktop tray (Pre-login worker) or pair-prelogin enable / disable.
Disabling requests a drain and shutdown. Enabling takes effect at next boot.

Security: no autologin or credentials. Windows Task Scheduler creates a limited
S4U boot task without replacing existing tasks. Session detection uses
the Windows API rather than a user-writable script. The worker reuses the
existing cluster pairing and the same idle protections (idle-engines.json)
the desktop uses, so GPU and VRAM rules are preserved.

At boot the worker retries the network with backoff. When the desktop starts
it asks the worker to drain and exit; the worker releases ownership so the
desktop connector can start. A stuck owner marker blocks startup; verify all
worker processes have exited before manual recovery. See prelogin/README.md
for S4U limitations and Windows validation gates.

Build and test from the repository:
  (cd windows/prelogin && go test ./...)
  (cd windows/prelogin && ./check.sh)
  (cd windows && node prelogin-desktop-test.cjs)
Windows hardware behavior (scheduled task at boot, WTS session detection,
broker drain) still needs testing on a real machine.
