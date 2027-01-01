# PAIR 2.9.2 · Performance and Request Explorer

## Before collecting data

Sign in to the gateway WebUI and open **Performance → Logging Settings**. The first start without saved settings uses **Detailed**, including upgrades from 2.9.0. A prior `PAIR_EXPLORER=1` is not consent to record content. Choose a level, review **Retention days**, then **Save settings**. The gateway keeps settings in its private Explorer directory. Invalid or unsafe settings fail closed.

| Level | New data |
| --- | --- |
| Off | No new usage history. Necessary routing state and hardware sampling are separate. |
| Basic | Performance aggregates only; no searchable exchanges or new client history. |
| Detailed | Per-request metadata, not prompts or replies. Labels such as purpose and model may themselves be sensitive. |
| Debug | Metadata plus sanitized previews up to 256 bytes per side, visible in detail and export. |
| Full Trace | Explicit confirmation required. Original submitted body before rewrites and client-facing response, including SSE and tools where present. Not hidden inference state. |

Use content capture only for informed users on a trusted private cluster. Headers, cookies and query strings are not captured as header maps. Common credential fields and Bearer strings are masked, not arbitrary prose, encoded arguments or split deltas. Treat Debug, Full Trace, old records and downloads as sensitive. Logging changes can discard queued/in-flight exchanges; they do **not** erase past records. Off still allows administrator review. `PAIR_EXPLORER=0` at startup locks logging off and disables history access; health, locked settings and client management remain available.

**0 days means manual deletion**, not immediate expiry. A positive value can permanently remove older indexed private exchanges when saved, on load and hourly. Confirm the deletion prompt only after reviewing backups. This does not wipe exports or change the separate 30-day worker charts. Reducing retention is not reversible by changing it back.

## Using Performance

- **Overview** groups hardware and chart totals by physical UUID. The host and `#basalt` have one selector entry but keep separate engine counters and deletion targets. Idle hosts and failures remain visible. Hardware samples are not request counts.
- **Clients** ranks reported tokens by default. Select a heading to sort, a trend for up to 24 recorded buckets, or a name for details and **Alias**. **History** filters by stable ID. Open **Manage aliases & keys** for access controls. Source IP is the direct peer, not a person. A proxy can obscure callers. `X-Pair-App` is self-reported; forwarded IP and claimed usernames are not trusted. There is no individual username provider. Generate a distinct high-entropy key externally (for example 32 random bytes encoded as base64url), enter its name and secret and choose **Add key**. Only a verifier is saved, not the secret; protect the private registry and use a secure transport. Named keys authorize inference, not administration. **Revoke** stops subsequent use, not in-flight work or other keys.
- **Request History** uses its own range (Day by default; Live covers 15 minutes). Open **Filters** for trace, client ID, exact worker or model. Remove an active filter with its ×. **Slow** marks requests lasting at least 10 seconds, separately from outcome. Sort the entire filtered result by time, client, node, input, output, speed, duration or status before paging in groups of 25. Expand one row for details. Usage summaries cover the range, not just search hits. Group by cluster, node, model, input context, client, source or trace. Export downloads the **whole selected range**, not the current page or search.
- **Request Inspector** accepts an ID or **Inspect request** from an expanded row. Read system messages, turns and tool calls/results before raw JSON or SSE. Missing content cannot be recovered from aggregates. `X-Pair-Trace` and `X-Pair-Purpose` are optional caller labels, not inferred explanations. Replay requires confirmation, sends a new request through current routing and authentication, and never runs tools. It may consume compute and create history. Missing, incomplete or redacted bodies cannot be replayed. Confirm deletion separately.
- **Routing** shows selected worker, affinity and reported retries. An absent attempt duration, error or queue measurement is unknown. Requested model is available on catalog routes or from a retained full request; actual model comes from a response or readable stats. Context capacity (`generation_settings.n_ctx`) is distinct from prompt tokens. Queue wait uses `timings.queue_ms` or `usage.queue_time`, not time to first output. TTFT measures first streamed output since proxy dispatch; TTFB starts earlier at gateway capture and measures first response bytes. Do not subtract them. Duration and queue values are seconds. Missing samples do not contribute to averages.

## Administration and recovery

The browser uses `/pair-ui/explorer/api/` with session and WebUI header. `/explorer/api/` requires the admin bearer. GET `health`, `usage`, `requests`, `requests/{id}`, `export`, `clients`, `settings`; POST `search`, `delete`, `replay`, `clients`, `settings` with JSON and management-origin checks. Full settings require `confirmFull:true`. Delete and replay require matching `id` and `confirm`. `ALL`/`ALL` deletes all indexed exchanges, not damaged or inflight files; unlinking is not secure erasure.

`${PAIR_STATE_DIR:-/data}/explorer` is private (0700, files 0600), not encrypted. Each exchange has a metadata header and gzip payload, published by hard link. Startup rebuilds the metadata and trigram index. Common searches can scan all files; memory, disk and inode use grow with history. Browser exports buffer a blob. Monitor health, free space and permissions. Inference never waits on capture storage. A shared 128 MiB byte budget and 256-entry queue limit outstanding work; pressure can cause incomplete or dropped records. The gateway's own 32 MiB request rule still applies. Process-local loss counters reset on restart. Abrupt termination may leave private `.capture-*` files. Preserve damaged files and restart to rebuild the index; dropped bytes cannot be restored.

Back up private state before upgrade. Roll back the gateway and UI together to `2.9.1` (`c580b8f`). If reverting further to `2.9.0`, **set `PAIR_EXPLORER=0` first**: 2.9.0 otherwise records full content and does not enforce 2.9.1 logging settings, named keys or aggregate opt-out. Retain the private registry for a later upgrade.

## Offline qualification

From `unraid/source/gateway`, run `go vet ./...`, `go test -race -count=1 ./...` and `PAIR_SYNTHETIC_UI=1 go test -v -count=1 -run '^TestExplorerBrowser$'` with local Playwright and Chrome (`CHROME_BIN` overrides the executable). Browser tests use loopback fixtures, including a 320,000-character system turn with synthetic reported 80,000 input tokens. Hardware charts, preview examples and an unavailable usage endpoint use explicit browser fixtures.

From `unraid`, run `for f in *-test.cjs; do node "$f" || exit 1; done`, `python3 explorer-ab.py` and `PAIR_AB_LONG=1 python3 explorer-ab.py`. The harness archives 2.9.0 (`467a0e0`) and compares it to explicit Full Trace, checking all 400 stored request/reply pairs per process. Five callers, 80 requests each, 50 ms synthetic upstream, 4,096 or 320,000 bytes of content. Long mode uses varied content and 1,024 SSE deltas flushed every 16 frames in both ABBAABBAAB and BAABBAABBA orders. Medians exclude final drain and verification. Each workload must independently stay below 1% throughput loss and 5 ms added p95. These are synthetic gateway checks, not GPU inference results.
