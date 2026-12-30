# PAIR Strata preview verification

Private test branch only. The stable baseline is Unraid 2.6.6 and desktop 2.6.4. The test sources now declare 2.7.0. Do not use the release workflow, the old repack script or a production state directory to test this branch.

See tests/RC1.txt for manual testing and rollback.

## What changed

- The gateway correlates a job with its observed response and retains up to 300 recent results in memory. The job card shows available input/output tokens, time to first output, prefill, decode, retries, affinity and duration. A cache preference is not proof of a KV hit. Gateway admin cancellation targets a single active request. A worker may take time to honor a disconnect.
- Discovery retries known private addresses from the paired roster using pinned identity. A new address must be learned first. Duplicate samples are filtered. A missing GPU reading is distinct from measured idle. Stale placement events are rejected, and a proxy crash retires local work.
- The Strata CLI inventory is coalesced and cached for one minute with short failure caching. The app host fallback checks loopback listeners and requires the manifest service identity. Performance routing prefers a warm model on tied cost and expires old residency data. The 32 MiB body limit is enforced early for declared oversized requests.
- RC1 enables external Basalt detection on supported desktops. Set PAIR_BASALT_DETECT=0 to opt out. Use only a trusted local engine on port 18080. A healthy, loaded, single-model endpoint is required. Upgrade Icarus first. Native Basalt is enabled by default and requires TCP 18081 from the gateway to the worker. Set PAIR_NATIVE_BASALT=0 for legacy transport. Older workers keep the existing authenticated transport. The managed preset takes precedence.
- PAIR_UNIFIED=1 enables additional broker engines. For an isolated gateway only, put catalog.json in PAIR_STATE_DIR. The following example requires replacing the model IDs and node UUID with actual values.

```json
{
  "fast": {"engine":"auto","model":"your-model"},
  "coding": {"engine":"basalt","model":"your-model","worker":"worker-uuid"},
  "general": {"engine":"ollama","model":"your-ollama-model"},
  "reasoning": {"engine":"strata","model":"your-model"},
  "vision": {"engine":"custom","model":"your-local-vision-model","localPort":18090}
}
```

Use pair/fast etc. at /v1/chat/completions. Automatic chat aliases compare eligible workers across Strata, Basalt, Ollama, LM Studio, llama.cpp and vLLM using the selected routing policy. Performance history is scoped by worker, engine and model. Explicit engine and worker selections remain pinned. Custom is for a trusted, loopback-only chat backend with /v1/models. The catalog is operator-configured and does not infer model capabilities. The RC image enables unified routing and buffering by default. Set both flags to 0 for baseline behavior.

## Reproduction on a clean Linux checkout

Use Go 1.27.5, Node 22, npm, patch, git and a C compiler for race tests. If the patch is still staged in .github/workflows, verification has not promoted it into source. Use the verification workflow first.

```bash
set -euo pipefail
for platform in windows omarchy unraid; do bash prepare.sh "$platform"; done
npm install --ignore-scripts --prefix work/test-deps typescript@5.9.3
for platform in windows omarchy; do
  ln -s "$PWD/work/test-deps/node_modules" work/"$platform"/desktop/node_modules
  (cd work/"$platform"; for f in *test.cjs; do node "$f"; done)
done
(cd unraid; node --check webui/app.js; for f in *test.cjs; do node "$f"; done)
(cd dual; node test.cjs; node remote-test.cjs; node detect-test.cjs)
for d in unraid/source/gateway work/unraid/gateway; do (cd "$d"; go test -race -count=3 ./...); done
for svc in nvpair-node-info nvpair-node-scanner nvpair-ui-broker nvpair-proxy nvpair-engine-manager; do
  (cd work/unraid/services/"$svc"; go test -count=1 ./...)
done
```

The local sandbox blocked one Unix socket and one interface enumeration test. The native CI jobs include both. The animation check measures SVG generation and redundant writes in a simulated DOM, not GPU rendering time.

## Release gates still open

1. Verify clean and upgrade installations in separate Windows and Omarchy test profiles. Check desktop launch, tray, settings, update verification, pause, draining, manual resume, five-minute idle resume and persistence through restart. Verify a managed model does not trigger its own pause. Verify external GPU pressure still triggers a pause. Test a read-only external Basalt process separately.
2. Run an isolated gateway against test workers with production credentials and live routing kept separate. Confirm pinned identities, rejoin, duplicate suppression, models, the Basalt accordion, history removal on disposable rows, wake rules, all four routing modes and the cache toggle.
3. Compare three simultaneous streaming requests and three buffered requests against baseline. Cancel exactly one stream, drop one worker before first output and check the final worker, retry count, timing, and lack of duplicate output. PAIR_BUFFER_CHAT=1 internally streams compatible single-choice chat requests with stream false or omitted, including tools, parallel tool calls and structured content. Unsupported options retain native timing. Check for intact JSON and tool arguments, cancellation, timeout, engine errors, disconnects and incomplete streams.
4. Compare cold and warm prompt latency, prefill, decode, VRAM, failed jobs and CPU with the same models, prompts and generation settings. Verify no stale work or orphan processes after restart. Check native GUI animation performance. Check pinned aliases when unavailable and custom endpoints with a missing model.
5. Build installers with all five rebuilt services and verified manifests. Validate the Docker image with no external webui mount. Verify rollback using the prior image digest and a separate snapshot of state. No desktop updater or registry changes until separately approved.

## 2.7.0 controls

Settings → Routing → Model aliases supports new, edited and removed mappings. Use PAIR_UNIFIED=1 to enable this on Icarus. The model list adds pair/ENGINE/MODEL identifiers as well as named aliases. Only an Icarus administrator can change mappings. Use PAIR_CUSTOM_PORTS for a comma-separated list of approved local OpenAI chat ports. The service must report its model at /v1/models. Existing custom mappings are also trusted. Enable PAIR_BUFFER_CHAT=1 separately to observe progress on compatible requests. Set both flags explicitly to 0 to preserve the original HTTP behavior.

Run the alias DOM test after installing jsdom@24 in a test directory and exposing its node_modules via NODE_PATH. The private test workflow builds disposable packages, checks their contents and stores RC archives as private Actions artifacts. No production rollout is part of this branch.
