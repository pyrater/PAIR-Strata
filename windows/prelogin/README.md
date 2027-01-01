# Opt-in Windows pre-login PAIR worker

Local implementation, **not Windows acceptance evidence**. The tray switch is off by default. It does not register tasks or grant permissions.

## Setup and removal

From the installed `resources` directory, as the already paired desktop account:

```
pair-prelogin install
pair-prelogin enable
pair-prelogin status
```

`install` takes no arguments. The system Windows PowerShell host calls the local Task Scheduler COM API with a boot trigger, current SID, limited run level, S4U and TASK_CREATE only. No autologin, credential prompt, secret on the command line or stored account credential. A name collision fails without updating, deleting or attempting to reconstruct a task. Registration may require administrator authorization for the boot trigger and batch logon rights; do not substitute a privileged service identity or elevate the worker. If registration fails, inspect policy and the existing task first.

Use `pair-prelogin disable` or uncheck **Pre-login worker** to request shutdown. After it has stopped, verify the action and principal of **PAIR Strata Pre-login Worker** before using `pair-prelogin uninstall` (deletes by name). Never uninstall an unrelated task after a collision. To roll back the code, revert the corrective commit locally only after disabling the feature; do not use the older registration flow.

## Startup and handoff

`run` waits for connectivity with bounded backoff. The paired account must have the same `%LOCALAPPDATA%\Nvidia Corporation\Personal AI Router` as Electron. `prelogin.json` is the switch; `idle-engines.json` supplies manual pause, GPU/VRAM parameters and paused engine names. The worker exclusively creates `prelogin-owner.json` before rechecking opt-in and Windows sessions. It requires a stable console ID, a connected console with no username, and no other interactive sessions. Console, remote and disconnected logons count. Missing information, a switch in progress, or denied WTS access prevents launch. Uncertainty during service requests pause. A logon, `prelogin-handoff.json`, opt-out or a stop command requests shutdown.

Each acquisition has a unique generation. The worker holds the marker open and checks its generation before launch, reporting and cleanup. It clears the prior profile lease before broker startup, even with a disabled preset. A superseded worker must stop its children without deleting its successor’s marker or lease.

The Windows connector and tray check for the marker **before** starting the supervisor and idle companion, even if the switch was just turned off. No marker means no wait and no handoff write. A marker, even stale or malformed, requires release. The connector fails after 120 seconds rather than starting over a possible live broker. On abnormal termination a marker may survive reboot. Disable the task, verify the worker, broker and supervised processes have exited, then remove only the orphan marker and retry the connector. Never use heartbeat age as proof of exit.

## Pinned contracts

- `resources/cli-bin/` contains the broker and ten worker binaries. The broker receives their absolute path flags and `--cluster-dir` pointing to `userData/cluster`. `pair-worker-link.exe` and `pair-gpu-sample.exe` remain directly under `resources`.
- `upstream/services/nvpair-ui-broker/broker.go` emits `app:ready` on stdio. The worker also checks the engine manager's `engine:get-installed` object (`engines` array). This proves RPC availability, **not** model health. The broker restores enabled intent. Automatic stop/start checks `manual_off` and ownership and tracks restore candidates because stop can clear enabled intent. Basalt runs separately under the same owner marker, as described below.
- Before shutdown, worker-link requests `draining` with reason `pc` and checks blocked/active acknowledgments. The broker's `workloads:get-initial` snapshot includes history; only completed, failed and cancelled records are terminal. Drain is bounded (90 seconds plus in-flight helper time); failures are returned, not reported as a clean drain. Shutdown still proceeds on timeout and may interrupt jobs. The admission lease may persist until the desktop signals ready or the lease expires. `shutdown` or stdin EOF initiates teardown. Failed readiness closes stdin and waits; forced termination or an unverified exit leaves the marker for inspection.

## Managed Basalt

Turn off Strata and explicitly enable the trusted local Basalt preset in the desktop before opting into pre-login. Both switches are required. No discovery, remote management, benchmark, updater, native acceleration endpoint or new identity. A missing, disabled or manually stopped preset does not launch Basalt. A malformed enabled preset fails closed. Keep the desktop profile, executable, source directory and model on local storage accessible to the limited task account. The saved `basalt-pair.json` accepts a UTF-8 BOM. Its one v2 model must match the saved alias exactly. The worker rebuilds `basalt-local.json` for GPU 0 and `127.0.0.1:17836`, then launches `basalt.exe serve --config <path>` in the source directory. GPU 0 must report compute capability 8.0, 8.6 or 8.9. An unknown or competing Strata state, occupied port, hot external GPU, high monitored VRAM or unavailable required counter prevents startup. Initial guard refusal ends the run; retry only after resolving the cause. During service, gaming triggers drain and pause; resume requires the configured idle interval and fresh checks. Session uncertainty can leave the worker paused until handoff.

During the 240-second load window the worker continues polling session, handoff and policy. Only the owned listener with `/health` loaded and exactly the expected ID at `/v1/models` can renew `%USERPROFILE%\.pair-basalt-live.json` (18 seconds) and report `basalt idle` via worker-link. No HTTP proxies or redirects. The lease is withdrawn before drain. After drain the worker terminates its direct child, waits for exit, verifies the listener is gone and checks Windows Job Object accounting after broker shutdown. Unverified descendants block desktop takeover; they are not killed by image name. Check nested job support under Task Scheduler, GPU visibility, listener PID (a separate serving subprocess is not accepted), proxy routing and inventory expiry on Windows. If the marker persists, follow the recovery procedure above.

## Offline verification and outstanding gates

Run `./check.sh` here and `node prelogin-desktop-test.cjs` in `windows` with TypeScript installed. Go tests use a separate stdio fixture with the checkout's actual `nvpair-shared/jsonrpc` codec, a POSIX child and injected HTTP transport, no service endpoints. Test from the repository, not a copied module without `upstream`. From the root, `python3 -B dual/prelogin-package-test.py` cross-builds the reuse-path worker and exercises both packaged startup gates against synthetic JavaScript. This does not validate the release archive. The packager requires Go and fails if the pinned ASAR anchors drift; verify the actual Windows archive with `dual/packaged-test.cjs` before publication.

Before publication verify registration and boot on Windows, WTS visibility across accounts and RDP, Wi-Fi timing, GPU sampling, packaged service startup, paired inference, real workload drain, process-tree exit and tray handoff. S4U has no delegated network credentials or EFS access. Confirm the limited token can read the paired profile and keys, query sessions and use application-authenticated networking. If these are unavailable, pre-login service remains unproven; do not broaden privileges. Cross-builds and protocol tests cannot establish these properties.
