PAIR CORE 2.8.6 • ICARUS • OFFLINE UNRAID / LINUX AMD64

See BASALT.md for optional setup, Best Performance routing and the automatic benchmark.
Use Icarus 2.8.6 with the 2.8.6 desktops.
Performance → Worker breakdown → trash icon clears the selected series across all retained dates after confirmation. A live worker can reappear with new samples. The node settings panel includes Basalt for supported workers.

Registry users should update ghcr.io/pyrater/nvidia-pair:latest from Unraid.
Keep /pair and existing security settings. The ZIP is for offline installation.
Use ? beside the mode to preview a simulated request. Best Performance is the new-install default.
Turn off Prefer cached conversations to skip prefix matching without changing engine caches.

Settings → Routing → Best Performance estimates completion time using active reservations,
GPU pressure, recent failures, model readiness and per-model worker speeds.
Your order breaks ties. Existing policies keep their settings. Predictions use
roughly four bytes per input token and up to 1024 output tokens (256 if unknown).
This estimate never limits generation. Timing profiles expire after a day.
Best Performance remembers successful chat message prefix hashes for 20 minutes in memory.
A changed prompt or worker restart can cause a cache miss. Affinity is a hint.

Performance shows up to 30 days of five-minute summaries from Icarus.
First output requires a stream with text or reasoning. Timings and token counts
depend on engine support. Only observed responses with a worker ID contribute.
Telemetry covers the first GPU and samples pause states once per minute.
The gateway checkpoints history once a minute under its existing data directory.
No chat text or raw request bodies are saved by these features.

Settings → Routing → Wake-on-LAN is opt-in per paired PC. Enable Ethernet wake
in firmware and the OS, use host networking on the same broadcast LAN, and
enter its wired MAC. Save for manual wake. For automatic wake also enter exact
model IDs, enable wake on demand and save. Configure PAIR to start with the PC.
When no eligible online worker advertises that model, an authenticated inference
request can send one UDP broadcast on port 9 and wait up to 90 seconds.
Requests above 8 MiB skip wake detection. Repeated packets to the same worker
are suppressed for three minutes. Active pause leases are honored. No sleep or
shutdown commands are sent. Request timeouts should allow for startup.
2.4.1 shows reported idle time and remaining delay on paused node cards.
Older clients show a plain badge. Stale countdowns stop after 25 seconds.

Unofficial NVIDIA PAIR PR 231 merge 774b52f. This release replaces the earlier
Unraid packages. It requires no old image, patch archive, compiler or Docker pull.
Includes the gateway, all 11 PAIR services used here, Strata routing, direct LAN
administration, pairing, engine settings, chat, worker tracing and job animations.
The worker PCs still run PAIR and Strata. No Windows installers or models are needed
on the NAS. No keys, trust records or live appdata are distributed with this ZIP.

COORDINATED AUTO-PAUSE • ICARUS, WINDOWS AND OMARCHY 2.4.1
Release alignment with the Windows and Omarchy 2.4.1 applications.
The gateway retains the 1.9.0 routing protocol. Use the full image to update.
Each desktop expects Icarus at 192.168.2.4 TCP 17830 (Strata proxy).
The API and WebUI stay on 17840. Use the existing cluster pairs and pins.
No admin keys, additional services or public ports are required. On Windows,
Test-NetConnection 192.168.2.4 -Port 17830 checks TCP reachability only.
Do not expose these ports to the internet.

Configure GPU, VRAM and desktop triggers via the tray > Engine auto-pause.
The desktop requests a pause over the existing mutually authenticated
PAIR connection. The proxy takes its worker ID from the pinned certificate.
It rejects new dispatches to that worker, including retries and Failover routing.
Draining means existing work is finishing. A short job can finish between
screen updates. Paused means routing is blocked and does not guarantee
every process has freed its memory. Resuming keeps the worker excluded
while PAIR restores engines. Priorities do not change. The normal health,
discovery and model eligibility checks still apply after release.

If Icarus cannot acknowledge the pause, the desktop retries and does not
auto-stop the engines. During a normal pause the worker renews its state
about every 6 seconds. Icarus saves worker-pauses.json under its data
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
desktop Overview refresh roughly every five seconds.

ROUTING
On Overview, drag a paired worker by its header or numbered grip onto another worker.
Dropping saves immediately in Best Performance, Load Balance or Failover. Focus the grip and press Up or Down
to move one place. NVIDIA Default disables dragging. Settings > Routing also lists offline workers.
Settings > Routing controls new Strata requests through Icarus. Drag rows
or use the arrows, then Save routing. Reload discards unsaved edits and
refreshes the list. The order is stored by host UUID in data/routing.json.
Without a saved order, Load Balance uses JoeGaming, MeganDesktop, then Poppy
(case insensitive). Other workers retain scheduler ordering on ties.
Load Balance favors lower combined load (pending work, GPU pressure and new
reservations), then uses the order to break ties among scheduled workers.
NVIDIA Default restores upstream scheduling. Failover tries the first eligible
worker in your list even when busy. Other nodes remain failover candidates.
Model eligibility, peer trust, explicit pins and timeout cooldown still apply.
The proxy reads changes on dispatch. Priority alone works with older desktops.
This custom proxy changes routing and keeps the X-Pair-Served-By trace.
The displayed upstream component versions identify their original bases.

ONE MOUNT
Host: /mnt/user/dockers/nvidia-pair  ->  Container: /pair  (read/write)
Windows: \\192.168.2.4\dockers\nvidia-pair
  webui/  index.html, style.css, app.js. Edit on the NAS and refresh your browser.
  data/   Private keys, node identity, peer pins, settings, cache and job history.
  webui-backup.*/  Created only when replacing existing UI files.
The data folder is private by design (UID 17840, GID 100, mode 0700). Access denied
from Windows there is expected. Do not run New Permissions on this folder. Keep
the share restricted to trusted admins. Anyone editing the UI can capture keys.
Unraid itself stores its Docker image layers and XML templates separately.

DASHBOARD 1.7
Both invitation dialogs distinguish a pending PIN from failure or rejection.
Both concentric gauges start at six o'clock and fill clockwise.
Model and Thinking share one row. The composer expands as you type.
Send with Enter, insert a line break with Shift + Enter. Stop cancels output.
The paired desktop gear opens engine sections immediately. Retry requests a
new status snapshot. An unavailable status does not imply a missing engine.
Expand the engine to request its settings separately. Refresh reloads that
editor. Apply validates, then asks for confirmation before changing anything.
The Icarus gear controls gateway display preferences.

CHAT PERFORMANCE
Max tokens defaults to 0. Chat omits max_tokens at zero. Model and server limits still apply.
Choose Thinking per turn. Default omits reasoning_effort. Other modes request
none, low, medium, high or xhigh. Model and server support varies. Unsupported
levels may fail or be ignored. No worker launch settings are changed.
Engine rates take priority. Approximate prefill divides prompt tokens (minus
reported cache hits) by time until first streamed output, including queue and
network delay. Approximate decode uses output tokens minus one over the time
between first and last output chunks, including streamed reasoning. Batching
can distort these estimates. A dash means unavailable. End-to-end includes
waiting and estimates four characters per token if usage is missing.
For comparisons, use New chat and a fresh, long prompt to limit cache reuse.

UPGRADE FROM 1.4.0, 1.5.0, 1.6.0, 1.7.x, 1.8.x OR 1.9.x ON ICARUS
Wait until idle, stop pair-core and back up the nvidia-pair directory privately.
Extract into a clean /mnt/user/Downloading/NVIDIA-PAIR folder outside appdata.
  bash /mnt/user/Downloading/NVIDIA-PAIR/install.sh --upgrade
Edit pair-core in Docker. Set Repository to local/nvidia-pair:2.6.0 and Apply.
Leave /pair and other options unchanged. The installer backs up changed HTML
and JS and keeps custom style.css. Press Ctrl+F5. Use the admin key to log in.
Test /healthz for ready and version 2.6.0, then verify peers and Chat.
For rollback stop the container, copy the backed-up web files into webui,
restore your previous Repository tag and Apply with the same /pair mount.

SETTINGS
The gear expands engine settings on a paired worker. The chart button returns
to telemetry. Ollama supports pull/load/unload. Select Strata models through
launch arguments. The Add node dialog accepts an unpaired PC on 192.168.2.0/24
or an eligible discovered private address. Confirm the pairing on the PC.
Settings > Cluster shows peers. Edit node opens its engine settings. Remove
and Leave change cluster trust and require typed confirmation. Use with care.
Settings > Service tests the broker and Strata proxy (no inference), lists
bundled component versions and controls persistent PAIR log verbosity. The
downloadable service report excludes keys and prompts. Use Unraid Docker for
container logs, stop, restart and autostart. Only install offline builds.
Desktop tray, Windows startup, destructive app reset and auto-update are omitted.
Jobs shows active jobs plus up to 100 per final state from available history.

FIRST SWITCH FROM 1.3.1 OR 1.3.1-ROUTE
1. Keep your old image. Wait for requests to finish, stop pair-core in Unraid
   and take a private backup of /mnt/user/dockers/pair-core and nvidia-pair.
   The migration expects the old /data mapping to be /mnt/user/dockers/pair-core.
2. Extract this ZIP into /mnt/user/Downloading so the NVIDIA-PAIR folder is there.
3. In the Unraid terminal:
   bash /mnt/user/Downloading/NVIDIA-PAIR/install.sh --migrate
   This loads the image, copies and verifies old state without deleting it, updates
   app.js and index.html, preserves custom CSS and checks read/write access.
   If a step fails do not change the running template. Check the printed error.
4. Docker > pair-core > Edit. Repository = local/nvidia-pair:2.6.0
   Remove the /data and /webui MAPPINGS only. Keep their files.
   Add Path, Name = PAIR appdata, Container Path = /pair,
   Host Path = /mnt/user/dockers/nvidia-pair, Access Mode = Read/Write.
   Network = Host. WebUI = http://[IP]:17840/ in Advanced View.
   Keep existing extra parameters including --init and /tmp tmpfs.
   Remove any custom --user setting. Apply. Do not run both containers.
5. Open http://192.168.2.4:17840/healthz and check version 2.6.0 and ready true.
   Refresh the dashboard with Ctrl+F5. Verify login, paired PCs and one Chat reply
   with the serving worker confirmed. If the worker model is offline start it first.
   Retain the old directory privately until satisfied. It is no longer in use.
   If the old container restarts before migration completes, avoid using two
   copies of the identity at once. The installer does not delete any old data.

FUTURE RESTORE OR NEW INSTALL
Extract the ZIP as above. Restore the whole nvidia-pair folder first if available.
Run: bash /mnt/user/Downloading/NVIDIA-PAIR/install.sh --install
Docker > Add Container > User templates > pair-core. Check the one path, host
network and repository above, then Apply. If a template already existed it is
left unchanged. Check its old path mappings or use the bundled my-pair-core.xml.
If pair-core already exists edit it instead. Use Unraid's Autostart switch.
An empty data folder makes a new identity and key. Pairing must then be repeated.
To keep the original keys and pairs, back up the folder with pair-core stopped
using a private Unraid backup that preserves numeric ownership and permissions.
A Windows drag-and-drop copy may skip data. If restoring from a trusted backup
without metadata, with PAIR stopped restore only data ownership and permissions:
  chown -hR 17840:100 /mnt/user/dockers/nvidia-pair/data
  chmod 700 /mnt/user/dockers/nvidia-pair/data
Only run those two lines on the new dedicated private data directory.
--install preserves existing UI edits. To intentionally replace all 3 UI files
from the archive after install, use install.sh --refresh-ui (backs up changes).
--verify checks package hashes without Docker. No Force Update on local images.

ACCESS
WebUI http://192.168.2.4:17840/ and API http://192.168.2.4:17840/v1
Direct HTTP management is scoped to 192.168.2.0/24 using this exact host and port.
HTTP is unencrypted. Only use a trusted LAN. Do not expose PAIR ports externally.
Use Unraid Terminal, not the container Console. This minimal image has no shell.
  docker exec pair-core pairctl key
  docker exec pair-core pairctl admin-key
  docker exec pair-core pairctl status
The first two print secrets. The admin key is generated on first use if absent.
For the 2.8.8 GHCR image, use admin-key to log in for the first time or for recovery.
Choose Settings > Service > WebUI password and enter the current password or
admin key and your new password twice. Choose a strong, unique password.
Spaces and punctuation are preserved. Saving signs out other browsers.
Check Remember me for 30 days on a trusted device. Lock revokes that session.
Without Remember me, a browser session lasts up to 24 hours. Credentials and
session records live in the persistent data volume. Keep key for inference clients.
Only use HTTP on a trusted private LAN. Use HTTPS where available.

2.8.8 shows the connecting IP and reverse DNS name when available for new
gateway requests. A reverse proxy will appear as the connecting client.
Last known badges are read-only while a pinned worker has no live model report.
Only live reports determine routing. Update desktop clients to 2.8.8 so incomplete
metadata cannot delete prior checks. Retest once if an older client erased them.
Only the WebUI and gateway are served here. Inference remains Strata only.

ROLLBACK FOR LEGACY MIGRATION
Stop the new container. To go back, restore your previous repository and old
/data and /webui mappings, and any prior UI files from backup. The old state
does not include later changes. Keep one instance running at most.
If the installer fails after copying data, verify the files and use --install
instead of retrying --migrate against an existing destination.

PACKAGE NOTES
pair-image.tar is a prebuilt Docker archive with OCI metadata. The installer
uses docker load, runs a version check and verifies the single mount. To rebuild
the same runtime without internet if the import format is unsupported, run
bash source/repack.sh from this folder, then bash install.sh --use-local --install
(or --use-local --migrate for the previous layout). The rootfs is self-contained.
Gateway source and tests are under source/gateway. Strata PR 231 is pinned to
774b52fa9a371469594a060c3b8570c3b4ed8e6d from NVIDIA/Personal-AI-Router.
source/worker.patch documents the proxy change already compiled into the image.
No source patch installation is required.


2.4.1 • Resume and node speeds
Update the gateway first. Resume now restores the engines PAIR suspended.
Enabling managed Strata while paused also clears the old countdown. Existing
auto-pause preferences stay active. New activity can pause a worker immediately
under the normal thresholds. Icarus waits for Strata health before routing.
Each worker shows separate mean prefill and decode rates from its last 20
timed completions through Icarus since gateway startup. Missing rates are
excluded. No prompt or completion text is stored in the averages.
