# PAIR Strata

Unofficial multi-platform source repository for a home inference cluster. Based on [NVIDIA Personal AI Router PR 231](https://github.com/NVIDIA/Personal-AI-Router/pull/231), snapshot `774b52fa9a371469594a060c3b8570c3b4ed8e6d`. The upstream snapshot is kept separate so platform changes can be reviewed independently.

| Directory | Source version | Contents |
| --- | --- | --- |
| [windows](windows) | 2.9.1 | Electron desktop, tray controls, GPU probe and experimental opt-in pre-login worker |
| [omarchy](omarchy) | 2.9.1 | Wayland activity detection, NVIDIA GPU monitoring, desktop settings and installer |
| [unraid](unraid) | 2.9.3 | Icarus gateway, Request Explorer, usage analytics, routing controls and Docker packaging |
| [worker-link](worker-link) | Shared | Authenticated pause protocol used by both desktops |
| [upstream](upstream) | 774b52f | NVIDIA source tree, dependency manifests and build documentation |

## Gateway 2.9.3 · desktops 2.9.1

Gateway-only refresh: ranked Clients, compact Request History and one physical host per Performance selector. Overview retains the host charts. No desktop upgrade required. Request details prioritize captured prompts, replies and measured performance. Technical details are collapsed. Roll back to gateway `2.9.2` if necessary.

**Gateway upgrade:** Without saved settings, 2.9.1 starts in Detailed (metadata only), even after 2.9.0. Existing history can still contain full prompts, replies and tools. **Performance → Logging Settings** controls new capture: Off, Basic, Detailed, Debug or Full Trace. Debug includes previews; Full Trace requires confirmation. Use only with informed users. Retention defaults to 0 (manual deletion); setting a positive age can immediately delete older history. `PAIR_EXPLORER=0` locks capture and history reads off. See [storage, access controls and rollback](unraid/REQUEST-EXPLORER.md).

Open **Performance → Overview** and select a host for machine charts. **Clients** ranks usage and offers **Manage aliases & keys**. Search **Request History**, expand a row and choose **Inspect request** for the structured conversation and measurements. **Routing** shows reported attempts. Replay sends a new inference request; it does not execute tools.

Windows and Omarchy remember dismissed error occurrences per profile across reconnects and restarts. A fresh matching running report resolves a failed remote start; later failures remain visible. The ledger is bounded to 4,096 occurrences and is memory-only if profile storage is unavailable.

### Previous release: 2.9.0

Unlike 2.9.1, this gateway captures full content by default. Set `PAIR_EXPLORER=0` before rollback if capture is not authorized.

- [Windows x64](https://github.com/pyrater/PAIR-Strata/releases/tag/windows-v2.9.0): [experimental pre-login support](windows/prelogin/README.md) is off by default. Registration is separate from the tray switch. Native cold boot, account permissions, GPU availability and live handoff are unverified. Keep ordinary sign-in startup available.
- [Omarchy x86-64](https://github.com/pyrater/PAIR-Strata/releases/tag/omarchy-v2.9.0): companion desktop update. No Windows pre-login component.
- Gateway: `ghcr.io/pyrater/nvidia-pair:2.9.0`. Retain the prior image and back up configuration before upgrading. Update one desktop at a time. Verify each unsigned desktop archive against the `.sha256` asset on its release page.

### Desktop 2.8.8

[Windows 2.8.8](https://github.com/pyrater/PAIR-Strata/releases/tag/windows-v2.8.8) and [Omarchy 2.8.8](https://github.com/pyrater/PAIR-Strata/releases/tag/omarchy-v2.8.8) work with Icarus 2.8.6. The workers report available updates to the gateway. Update one worker at a time.

In the desktop tray, select **Engine auto-pause → Follow display power** to pause while the display is on and resume when it sleeps. Keep the PC awake. The option starts off and replaces the input, GPU and VRAM rules while enabled. Running jobs drain before pause. Manually stopped engines remain off. Windows reads session display notifications and Omarchy checks Hyprland DPMS. A physical monitor switch may leave the operating system reporting an active display.

Desktop 2.8.8 retains saved capability tests through incomplete engine reports. Tests apply only when the model and its relevant settings match. A manual retest replaces the saved result.

### Gateway 2.8.6

[PAIR Strata 2.8.6](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.8.6) keeps Windows desktop compositor memory from holding the idle timer while retaining GPU activity checks. Windows and Omarchy remember paused Basalt across app restarts. A running Ollama on 11434 keeps that port without a warning when PAIR can use another. Unrecognized conflicts and failed startup still produce warnings.

## Previous releases

[PAIR Strata 2.8.5](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.8.5) adds managed Basalt preset controls to Icarus. Update the gateway and desktop workers. A paired administrator can edit vision mode, context and concurrency. Model selection, executable paths and networking stay local. Saving a stopped preset leaves it off. Applying changes to an active preset requires a confirmed idle restart. Verify vision with the eye icon after loading a compatible projector.


[PAIR Strata 2.8.4](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.8.4) remembers individual capability tests on each PC across restarts, model unloads and auto-pause. It keeps manually stopped engines off through pause recovery and application restarts. Icarus verifies the returned status after a stop. On Linux host Poppy, PAIR recognizes the user service `poppy-strata-qwen4.service` by its listener’s cgroup on port 17832. Manual OFF stops it and disables previously enabled startup. Manual ON starts it and restores that setting. Automatic pauses leave startup unchanged. See [routing behavior](tests/TASKS.md) before updating.

### Earlier updates

[Unraid 2.7.1](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.7.1) adds compact trash icons and confirmation prompts for worker history and model aliases. Windows and Omarchy remain on 2.7.0.

[PAIR Strata 2.7.0](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.7.0) enables unified model aliases, progress for compatible non-streaming chat, job diagnostics and native Basalt. Update Unraid before the desktops. See [upgrade and rollback](tests/UPGRADE.txt) for connection requirements and [validation](ROADMAP-VALIDATION.md) for outstanding hardware checks.

## Previous versions

[Unraid 2.6.5](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.6.5) groups duplicate unverified discovery cards with the verified PC at the same address. Raw records remain in /overview. The desktop release stays at 2.6.4.

[2.6.4](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.6.4) adds remote desktop updates. Install 2.6.4 or later locally on each PC once and sign in to GitHub CLI there. On Icarus, use Update on an individual paired card and confirm the exact target. The desktop checks its own stable release channel, verifies the package, waits for Icarus requests and local PAIR jobs to finish, then restarts PAIR. Only one desktop update can be requested at a time. Check the returning version for success. Older desktops require a local update. Use the dashboard only on a trusted LAN or over HTTPS.

[2.6.3](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.6.3) shows each desktop's PAIR version on Icarus. The amber Update label compares the reported version to the running gateway. It does not query GitHub. Older clients and expired reports show Unknown. Reports refresh about every seven seconds and expire after 30 seconds.

[2.6.2](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.6.2) moves Basalt to the desktop node card and engine settings. A configured preset is controllable by the paired Icarus administrator. Desktop peers can see its status. Routing previews show two requests. Icarus displays the last unusual outcome for up to an hour on each worker, including retries with a known destination, incomplete responses and missing timings. Averages still require engine timing data.

[Unraid 2.6.1](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.6.1) adds animated routing examples and optional conversation affinity under Best Performance. Existing modes and order carry over. [Windows](https://github.com/pyrater/PAIR-Strata/releases/tag/windows-v2.6.1) and [Omarchy](https://github.com/pyrater/PAIR-Strata/releases/tag/omarchy-v2.6.1) 2.6.1 correct the desktop startup failure in 2.6.0. If 2.6.0 cannot start, install the complete archive into a fresh program directory after quitting PAIR, keeping the old directory as a backup.

[PAIR Strata 2.6.0](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.6.0) adds optional Basalt-Ampere on compatible Windows and Omarchy workers. [Setup and benchmark instructions](dual/README.md). Update Unraid first using ghcr.io/pyrater/nvidia-pair:latest. Windows and Omarchy installers are also published to their platform-specific updater channels.

## Resume and speed reporting in 2.4.1

Use **Resume now** in the desktop tray or on a paused Icarus card. Starting managed Strata also resets the pause watcher. Auto-pause remains enabled with the existing thresholds and no grace period. A worker must confirm Strata health before Icarus resumes routing.

Cards report mean prefill and decode tokens per second for the last 20 timed completions per worker since gateway startup. Each value excludes missing measurements. Icarus uses the final serving worker and keeps only numeric summaries.

## Coordinated pause

Deploy the full gateway first. A desktop asks Icarus to stop new dispatches, waits for existing jobs to finish, then stops managed engines. Routing stays blocked during startup. The pause lease expires after 180 seconds without renewal. Direct traffic to a worker bypasses Icarus.

This private deployment uses a specific LAN, gateway address and worker priorities. Review worker-link/main.go, unraid/source/gateway/manage.go and unraid/source/worker.patch before deploying elsewhere. Keep live keys, cluster certificates, model files and state out of Git.

## 2.4.0 coordinated pause

Use the tray's **GPU processes and exclusions** menu on either OS. Filtering uses process ancestry, Strata pair runtime records, and engine listener ownership. The exact Steam webwallpaper64.exe path defaults to excluded on JoeGaming only. Avoid excluding shared interpreters. The detectors are reconstructed from observed behavior. Hardware validation remains necessary.

External GPU requires two consecutive samples. VRAM triggers immediately. Restarting a paused GUI starts a fresh idle interval. Missing GPU readings hold the pause. A manual pause has no countdown. Icarus extrapolates elapsed time between reports, hides stale timers, and waits for an explicit ready state. The 180-second connectivity lease remains independent. Per-process names stay local. Run `node countdown-test.cjs` from unraid to verify the timer.

## Prepare and test

Use Bash, patch, Go 1.25 or compatible, Node and npm. Run from the repository root. Each preparation creates an independent working tree and refuses to overwrite an existing one.

```bash
bash prepare.sh windows
bash prepare.sh omarchy
bash prepare.sh unraid
(cd windows/probe && go test ./...)
(cd windows/prelogin && go test ./...)
(cd work/unraid/gateway && go test ./...)
(cd work/unraid/services/nvpair-proxy && go test -run TestIcarusPause .)
for target in windows omarchy; do
  (cd work/$target/desktop && npm ci && npx electron-vite build)
  (cd work/$target && node test.cjs)
done
(cd work/omarchy && node activity-test.cjs)
(cd windows && node prelogin-desktop-test.cjs)
```

See [upstream development notes](upstream/docs/developing.mdx) for the underlying app. Build services/worker-link for the target OS and place pair-worker-link or pair-worker-link.exe under Electron resources. For Windows also build windows/probe as resources/pair-gpu-sample.exe and windows/prelogin as resources/pair-prelogin.exe. The Unraid build uses the patched proxy and the gateway in work/unraid.

## Distribution

This is a source snapshot. The install scripts, repack script and platform README files describe the packaged releases and require their corresponding runtime files. Do not run those installers directly from this checkout. RELEASES.sha256 records release ZIP checksums. No packaged apps, model weights or Docker image are included. The Omarchy release supersedes the earlier Linux availability note in the Unraid guide.

See LICENSE, THIRD_PARTY_NOTICES.md and unraid/licenses for upstream terms and attributions.

## Windows updates
[Windows 2.4.0](https://github.com/pyrater/PAIR-Strata/releases/tag/windows-v2.4.0) adds per-process dedicated VRAM monitoring and private release checks. Use GitHub CLI on each PC and sign in with an account that can read this private repository. See [Windows notes](windows/README.txt).

Build windows/installer for windows/amd64 as resources/pair-install.exe and windows/prelogin for windows/amd64 as resources/pair-prelogin.exe. Package desktop/out under app.asar/out and copy out/resources/icons/logo.ico into app.asar/resources/icons/logo.ico too. Run node update-test.cjs inside work/windows after npm ci in desktop. Publish stable tags named windows-vX.Y.Z with a full PAIR-Strata-Windows-x64-X.Y.Z.zip containing the PAIR-Strata/ directory. Keep the version in windows/desktop/src/shared/constants/strata-version.ts synchronized. Uploaded assets must have a GitHub SHA-256 digest.

## Omarchy updates

[Omarchy 2.4.0](https://github.com/pyrater/PAIR-Strata/releases/tag/omarchy-v2.4.0) uses NVIDIA per-process framebuffer readings and GPU activity to pause managed engines. [Setup and upgrade notes](omarchy/README.txt) cover GitHub CLI access and monitor settings.

Run node update-test.cjs in work/omarchy after installing desktop dependencies. Package omarchy/pair-update.sh under PAIR/resources alongside the Linux pair-worker-link binary. Package the desktop build under app.asar/out with the tray icons in app.asar/resources/icons. Regenerate the package SHA256SUMS before creating the ZIP. Use stable omarchy-vX.Y.Z tags and PAIR-Strata-Omarchy-x86_64-X.Y.Z.zip containing PAIR-Omarchy/. The Linux updater ignores Windows and Unraid tags.
