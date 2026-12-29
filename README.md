# PAIR Strata

Unofficial multi-platform source repository for a home inference cluster. Based on [NVIDIA Personal AI Router PR 231](https://github.com/NVIDIA/Personal-AI-Router/pull/231), snapshot `774b52fa9a371469594a060c3b8570c3b4ed8e6d`. The upstream snapshot is kept separate so platform changes can be reviewed independently.

| Directory | Release | Contents |
| --- | --- | --- |
| [windows](windows) | 2.4.1 | Electron desktop changes, tray controls, GPU probe and controller tests |
| [omarchy](omarchy) | 2.4.1 | Wayland activity detection, NVIDIA GPU monitoring, desktop settings and installer |
| [unraid](unraid) | 2.5.0 | Icarus gateway, proxy patch, dashboard, routing controls and Docker packaging |
| [worker-link](worker-link) | Shared | Authenticated pause protocol used by both desktops |
| [upstream](upstream) | 774b52f | NVIDIA source tree, dependency manifests and build documentation |

## Current release

[Unraid 2.5.0](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.5.0) adds Smart routing with chat prefix affinity, a 30-day Performance dashboard and opt-in Wake-on-LAN. See [configuration](unraid/README.txt).

[Download PAIR Strata 2.4.1 for Windows and Omarchy](https://github.com/pyrater/PAIR-Strata/releases/tag/v2.4.1). On Unraid dockers update the repo to ghcr.io/pyrater/nvidia-pair:latest first. For offline use only, the Unraid ZIP includes the full image. For offline installs follow [the upgrade instructions](unraid/README.txt) and set the Unraid repository to `local/nvidia-pair:2.5.0`. Desktop updaters use their own platform-specific tags.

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
(cd work/unraid/gateway && go test ./...)
(cd work/unraid/services/nvpair-proxy && go test -run TestIcarusPause .)
for target in windows omarchy; do
  (cd work/$target/desktop && npm ci && npx electron-vite build)
  (cd work/$target && node test.cjs)
done
(cd work/omarchy && node activity-test.cjs)
```

See [upstream development notes](upstream/docs/developing.mdx) for the underlying app. Build services/worker-link for the target OS and place pair-worker-link or pair-worker-link.exe under Electron resources. For Windows also build windows/probe as resources/pair-gpu-sample.exe. The Unraid build uses the patched proxy and the gateway in work/unraid.

## Distribution

This is a source snapshot. The install scripts, repack script and platform README files describe the packaged releases and require their corresponding runtime files. Do not run those installers directly from this checkout. RELEASES.sha256 records release ZIP checksums. No packaged apps, model weights or Docker image are included. The Omarchy release supersedes the earlier Linux availability note in the Unraid guide.

See LICENSE, THIRD_PARTY_NOTICES.md and unraid/licenses for upstream terms and attributions.

## Windows updates
[Windows 2.4.0](https://github.com/pyrater/PAIR-Strata/releases/tag/windows-v2.4.0) adds per-process dedicated VRAM monitoring and private release checks. Use GitHub CLI on each PC and sign in with an account that can read this private repository. See [Windows notes](windows/README.txt).

Build windows/installer for windows/amd64 as resources/pair-install.exe. Package desktop/out under app.asar/out and copy out/resources/icons/logo.ico into app.asar/resources/icons/logo.ico too. Run node update-test.cjs inside work/windows after npm ci in desktop. Publish stable tags named windows-vX.Y.Z with a full PAIR-Strata-Windows-x64-X.Y.Z.zip containing the PAIR-Strata/ directory. Keep the version in windows/desktop/src/shared/constants/strata-version.ts synchronized. Uploaded assets must have a GitHub SHA-256 digest.

## Omarchy updates

[Omarchy 2.4.0](https://github.com/pyrater/PAIR-Strata/releases/tag/omarchy-v2.4.0) uses NVIDIA per-process framebuffer readings and GPU activity to pause managed engines. [Setup and upgrade notes](omarchy/README.txt) cover GitHub CLI access and monitor settings.

Run node update-test.cjs in work/omarchy after installing desktop dependencies. Package omarchy/pair-update.sh under PAIR/resources alongside the Linux pair-worker-link binary. Package the desktop build under app.asar/out with the tray icons in app.asar/resources/icons. Regenerate the package SHA256SUMS before creating the ZIP. Use stable omarchy-vX.Y.Z tags and PAIR-Strata-Omarchy-x86_64-X.Y.Z.zip containing PAIR-Omarchy/. The Linux updater ignores Windows and Unraid tags.
