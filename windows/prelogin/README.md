# Opt-in Windows pre-login PAIR worker

`pair-prelogin` is an opt-in backend that serves PAIR **before any interactive
session exists**: it starts at boot, waits for the network, takes single
ownership of the broker, serves Icarus requests, and hands off safely to the
desktop when a user logs in. It is a separate Go module
(`windows/prelogin`) so the feature stays isolated from the desktop and the
installer.

## Lifecycle

The worker is a state machine (`worker.go`). Phases:

| Phase | Meaning |
| --- | --- |
| `waiting-network` | Wi-Fi is not up yet; retry with backoff (see below). |
| `starting` | Acquire single ownership, start the broker. |
| `serving` | Owns the broker and serves PAIR. |
| `paused` | Engines held off: idle protection, session uncertainty, or manual pause. |
| `manual-off` | An operator turned the worker off; released and exited. |
| `draining` | Finishing active jobs before handoff. |
| `stopped` | Ownership released; exiting. |

`Run` waits for the network, acquires ownership, starts the broker, then loops
on `Step` every 2s. `Step` is the testable core and evaluates, in order:

1. **Operator command** (`prelogin-command.json`): `off` sets manual-off and
   stops; `stop` stops; `on` clears manual-off.
2. **Opt-in switch** (`prelogin.json`): flipped off while serving → stop.
3. **Handoff request** (`prelogin-handoff.json`): the desktop asks the worker
   to drain and exit. Requests older than the worker's own boot time are stale
   leftovers from an earlier boot and are ignored, so a worker that starts after
   the last login does not exit immediately.
4. **Session state** (WTS API): `unknown` → pause rather than guess; `active` →
   hand off; `none` → keep serving.
5. **Idle protection**: the same GPU/VRAM policy the desktop uses.

On handoff or stop the worker drains the broker, stops it, releases ownership
and exits. Context cancellation (SIGINT/SIGTERM) drains and releases too.

## Wi-Fi delay/retry

At boot the Wi-Fi adapter is often not yet associated. `netwait.go` probes
reachability (TCP dial to `1.1.1.1:53`, 2s timeout) with exponential backoff
from 2s to a 30s ceiling, up to 30 attempts, with jitter, and an interruptible
sleep so shutdown is never blocked by a backoff. Only a reachable probe lets
the worker proceed.

## One owner for broker/engine

`owner.go` keeps a single owner record (`prelogin-owner.json`) with pid, host,
phase and timestamps — no secrets. `Acquire` fails with `ErrOwned` when another
**live** process holds the record; a stale heartbeat (older than the lock
timeout, default 15s) permits takeover. The worker heartbeats every step so the
desktop can see it is alive, and the desktop's tray reads the same record to
decide when the worker has handed off. The broker and engines have exactly one
owner at a time: the worker while pre-login, the desktop after handoff.

## Safe interactive desktop handoff

Two independent signals trigger the handoff:

- The desktop writes `prelogin-handoff.json` at startup (`tray.ts` →
  `requestHandoff('desktop-starting')`).
- The WTS session source reports an active interactive session.

Either way the worker drains active jobs, stops the broker, releases ownership
and exits, so the desktop never fights it for the broker.

## Idle input/game protections preserved

`idle.go` reads the **same** `idle-engines.json` the desktop writes and samples
the GPU through the **same** `pair-gpu-sample.exe`, so the pre-login worker
pauses engines on the exact GPU/VRAM thresholds the desktop uses:

- Two consecutive high-GPU samples (≥ `limit`) or a high VRAM reading (≥ `mib`)
  means busy → pause.
- Once idle for `minutes` with no busy signal → resume.
- Manual pause (`manual`) holds engines off; the user's restore list (`paused`)
  and hand-turned-off engines (`manual_off`) are honoured.
- A missing or unreadable config falls back to the desktop's factory defaults,
  so the worker still protects the engines. A failed sample never wakes a
  paused worker.

## Pause on session uncertainty and manual-off

- **Uncertainty**: if the session state cannot be read (WTS error or
  `SessionUnknown`), the worker pauses instead of guessing, so it never fights
  the desktop for the broker.
- **Manual-off**: an `off` command or the opt-in switch flipped off stops the
  worker and releases ownership; it stays off until re-enabled.

## Security

- **No autologin.** The worker runs as a scheduled task under the configured
  account; it never logs the user in.
- **No plaintext passwords.** `install` passes the account password to
  `schtasks` once, transiently (`/RU` / `/RP`); it is not persisted in the
  config, the owner record or any file the tray reads.
- **No elevated user-controlled binaries.** Session detection uses the WTS API
  via `syscall` + `LazyDLL` (kernel32), not a shell or a user-writable script.
  The GPU sampler is the existing `pair-gpu-sample.exe`.
- **Reuses the paired identity.** The cluster directory (`<userData>\cluster`)
  and the desktop's config are read in place; nothing is copied or re-paired.

## Files (all in the desktop's user-data directory)

| File | Written by | Purpose |
| --- | --- | --- |
| `prelogin.json` | tray / `enable`/`disable` | opt-in switch (`enabled`, optional `note`). |
| `prelogin-owner.json` | worker | owner record (pid, host, phase, timestamps). |
| `prelogin-handoff.json` | desktop tray | handoff request (`requestedAt`, `reason`). |
| `prelogin-command.json` | tray | one-shot operator command (`off`/`stop`/`on`). |
| `idle-engines.json` | desktop | idle protections (shared, read-only for the worker). |

## Subcommands

```
pair-prelogin run                 serve (scheduled task entrypoint)
pair-prelogin install [-user U] [-password P]   register the scheduled task
pair-prelogin uninstall           remove the scheduled task
pair-prelogin status              report task and owner state
pair-prelogin enable              turn the opt-in switch on
pair-prelogin disable             turn the opt-in switch off
pair-prelogin version             print the version
```

`install` registers the scheduled task `PAIR Strata Pre-login Worker` with an
`ONSTART` trigger, running as the configured user "whether the user is logged
on". If a task already exists, its XML is backed up first and restored if the
new `/Create` fails (rollback). `uninstall` removes the task.

## Build and test

Cross-build the Windows binaries from any host with a Go toolchain (no cgo, no
Windows SDK needed):

```sh
./build.sh          # builds pair-prelogin.exe (GOOS=windows GOARCH=amd64)
./check.sh          # vet + tests for prelogin, probe, installer + cross-builds
```

The desktop overlay (`windows/desktop/src/electron/prelogin.ts`) has a runnable
regression test that also checks the file names stay in sync with `paths.go`:

```sh
cd ../.. && cd windows && node prelogin-desktop-test.cjs
```

Go tests run on any host (all dependencies are injected):

```sh
go vet ./... && go test -count=2 ./...
```

## Remaining Windows live gates

These need a real Windows machine and are not exercised by the unit tests:

- The scheduled task actually starts at boot and serves before login.
- WTS session detection on a real console session.
- The broker/engines start and drain under the real `nvpair-*` binaries.
- Wi-Fi association timing on the target hardware.
- The tray toggle and handoff against a live desktop.