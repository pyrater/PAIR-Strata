# PAIR Strata 2.6.3 · Basalt-Ampere preview

Update the Icarus gateway first. Then update each desktop through Settings → Service.
Existing Strata settings remain in place. Basalt is optional and starts disabled.

## Desktop setup

1. On a supported PC with NVIDIA GPU 0 reporting SM 8.0, 8.6 or 8.9, install a trusted [Basalt-Ampere release](https://github.com/dunkman/Basalt-Ampere/releases) and its runtime dependencies separately. Run basalt doctor. RTX 20-series machines can continue using Strata. No model packs or CUDA libraries are included.
2. Prepare a single-model v2 JSON file based on example.json. Use a compatible local model, with an absolute file path for any auxiliary files. Specify the exact model ID served by Strata as the alias only when the models are interchangeable. Alias equality cannot verify weights, templates, context length, quantization or tool support. PAIR copies the model options, fixes GPU 0 and replaces the server settings with loopback on TCP 17836. Import again after editing.
3. On the local node card choose Set up Basalt or open the node gear → Basalt → Choose executable and config. Select basalt.exe or basalt and the JSON file. Check both paths. Once configured, the paired Icarus administrator can start or stop this preset. Other desktop peers display status only.
4. To benchmark, start PAIR-managed Strata with the matching model, wait for idle, then use Basalt → Benchmark both engines. The test drains this worker, times one warmup and two measured 128-token-limit synthetic calls per engine in sequence, then attempts to restore Strata. Avoid changing engines during a test. External GPU activity can interrupt the comparison. Check the desktop after any interrupted restore.
5. To serve Basalt, stop Strata on this PC, then turn on the Basalt switch. Run one engine per worker GPU. Do not enable Strata concurrently via the original desktop controls. Leave Strata running on other workers. Managed Basalt uses the existing PAIR proxy on the default TCP port 17830 and a short-lived authenticated inventory. No additional inbound ports are required.
6. On Icarus choose Settings → Routing → Best Performance. All clients retain the same endpoint. For the initial release use chat completions. The node settings and Performance tab show latest comparison results for connected workers. Lower elapsed time wins this test. Rates require engine timings. A missing rate is not estimated. Benchmarks seed otherwise missing Best Performance speed estimates for a day. The benchmark does not switch the default engine.

The engine registry is renewed every seven seconds and expires after 30 seconds. Automatic start requires the PAIR desktop running with saved configuration. After startup or a network interruption allow time for rediscovery. Basalt starts as a child of PAIR. The desktop log is basalt-start.log in the profile folder. Avoid sharing it without reviewing local paths. If needed, turn off Basalt and resume normal Strata use.

## Build notes

The pinned upstream tree is unchanged. The gateway and both desktops share the proxy patch in unraid/source/worker.patch. Use bash prepare.sh unraid for the patched services tree. Cross-build nvpair-proxy and worker-link from that tree for each OS with Go and CGO disabled. Include basalt.cjs alongside pair-worker-link under Electron resources. The release packaging script refreshes the desktop code inside the previous verified x64 packages. Run node dual/test.cjs on Linux with Node 22+ to check the local controller with fake engines.
