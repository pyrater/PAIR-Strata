# Task routing in 2.8.3

Update Icarus, then the Windows and Omarchy desktops. Allow two check-ins after loading a model. The worker polls PAIR and loopback engine metadata every seven seconds. Live reports expire after 30 seconds. The gateway retains the last nonempty inventory for up to seven days for waiting and wake decisions only. A reboot or disconnection cancels in-memory requests.

On a paired Icarus card, each model row shows vision, tool calling, thinking, video, JSON schema and reported audio input. Green means enabled, blue advertised, orange disabled, red inconclusive and dashed unknown. Hover or focus for evidence. A question mark indicates missing context data. Missing parallelism defaults to one slot. Only metadata is reported, never launch commands or prompt content. The first twelve distinct models with supported identifiers are reported per machine.

Capabilities depend on the running engine. PAIR uses active launch options for managed Strata and runtime metadata when supplied. Ollama reports loaded models and model information. LM Studio uses its loaded inventory. Basalt, llama.cpp and vLLM use model metadata where available. Some engines do not expose tools, audio or schema support. Image and video require separate positive evidence. For tool requests the router prefers confirmed free workers, then permits loaded Strata or Basalt workers with unknown tool metadata if other requirements match. An explicit tools-off signal always wins. Past tool messages alone do not request a new tool call.

Click an eligible icon on an updated desktop’s model row to test only that feature. Older workers remain read-only. The paired worker must be idle within 30 seconds. It temporarily reserves the node and uses one synthetic request on that loaded model for up to 20 seconds plus metadata checks. No tools are executed or settings changed. Passing results apply only to the observed runtime for up to 30 minutes. A missed response is inconclusive and does not override positive runtime metadata. No automatic test calls.

Use the Icarus endpoint. Direct connections to workers bypass the queue. A literal model keeps its existing engine pool, while an automatic alias can compare engines. Explicit pins are respected. Custom local aliases and legacy workers cannot confirm specialist capabilities. Short text remains compatible with legacy workers. Context is estimated from text, requested output and an image allowance, not measured by each tokenizer. Above 8192 estimated tokens a reported context is required.

Settings → Routing → Task routing and queue controls matching, waiting, specialist preservation, progress notices and limits. Save routing to apply changes. Disable matching to restore the previous dispatch behavior. The default wait is 600 seconds for up to 50 queued requests, with a 256 MiB queued body budget. A compatible idle worker can serve unrelated work. Waiting streams may receive HTTP 102 progress notices every 15 seconds. Client deadlines still apply. Disconnect or cancel from Jobs to stop waiting. A previously confirmed offline worker may be woken using its existing automatic Wake-on-LAN model rule. A paused worker stays paused.

If no known configuration matches, the gateway returns 422. A full queue returns 429, disabled waiting returns 503 when busy and expiration returns 504. An already committed response cannot be moved to a different worker.

## Live checks

1. Use the same model on two machines with different vision settings. Confirm card states and send image and text requests together. Only a confirmed vision runtime may receive an image.
2. Pause the vision worker. Send an image, verify the queue clock and cancel. Repeat, allow resume and confirm the final worker. Test a sleeping worker separately if wake is configured.
3. Check tool and structured output support on the actual engines before relying on agent workloads. Verify both streaming and non-streaming clients and their own timeouts.
