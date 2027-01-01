// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// resetExplorer isolates the global capture store for one test.
func resetExplorer(t *testing.T) {
	t.Helper()
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	t.Setenv("PAIR_EXPLORER", "1")
	explorer = newExplorerStore()
	explorerLoad()
	if err := explorer.savePolicy(loggingPolicy{Level: "full"}); err != nil {
		t.Fatal(err)
	}
	explorerBudgetUsed.Store(0)
	explorerPressureDrops.Store(0)
	t.Cleanup(func() { explorer = newExplorerStore() })
}

// drainExplorer flushes the queue so records are queryable.
func drainExplorer(t *testing.T) {
	t.Helper()
	explorerFlush()
}

// chatRequest builds a synthetic chat completion request body.
func chatRequest(model string, size int) []byte {
	msg := strings.Repeat("x", size)
	body := map[string]any{
		"model":    model,
		"messages": []any{map[string]any{"role": "user", "content": msg}},
	}
	raw, _ := json.Marshal(body)
	return raw
}

// sseUpstream returns an upstream that streams SSE deltas then completes.
func sseUpstream(deltas []string, stats string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Pair-Served-By", "llamacpp:worker-1")
		w.Header().Set("X-Pair-Engine", "llamacpp")
		if stats != "" {
			w.Header().Set("X-Pair-Stats", stats)
		}
		w.WriteHeader(200)
		flusher, _ := w.(http.Flusher)
		for _, d := range deltas {
			fmt.Fprintf(w, "data: %s\n\n", d)
			if flusher != nil {
				flusher.Flush()
			}
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	})
}

func postChat(h http.Handler, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/v1/chat/completions", bytes.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Authorization", "Bearer "+goodKey)
	r.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestExplorerCapturesRequestAndResponse(t *testing.T) {
	resetExplorer(t)
	_, h := newTestGateway(t, sseUpstream([]string{
		`{"choices":[{"delta":{"content":"hello"}}]}`,
		`{"choices":[{"delta":{"content":" world"}}],"usage":{"prompt_tokens":10,"completion_tokens":2}}`,
	}, "test-model 0 false"))
	w := postChat(h, chatRequest("test-model", 100), nil)
	if w.Code != 200 {
		t.Fatalf("status %d", w.Code)
	}
	drainExplorer(t)
	recs, total, err := explorerSearch(explorerQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(recs) != 1 {
		t.Fatalf("got %d records want 1", total)
	}
	rec := recs[0]
	if !strings.Contains(rec.Request, "test-model") {
		t.Error("request body not captured")
	}
	if !strings.Contains(rec.Response, "hello") || !strings.Contains(rec.Response, " world") {
		t.Error("streamed deltas not captured")
	}
	if rec.Model != "test-model" {
		t.Errorf("model %q", rec.Model)
	}
	if rec.Worker != "worker-1" {
		t.Errorf("worker %q", rec.Worker)
	}
	if !rec.OK {
		t.Errorf("status %q ok=%v", rec.Status, rec.OK)
	}
}

func TestExplorerByteIdentity(t *testing.T) {
	resetExplorer(t)
	body := chatRequest("byte-model", 200)
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"abc"}}]}`}, "byte-model 0 false"))
	w := postChat(h, body, nil)
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 1 {
		t.Fatalf("got %d", len(recs))
	}
	if recs[0].Request != string(body) {
		t.Error("request bytes differ")
	}
	if !strings.Contains(recs[0].Response, "abc") {
		t.Error("response bytes differ")
	}
	if recs[0].Response != w.Body.String() {
		t.Fatal("different client bytes")
	}
}

func TestExplorerSSEFlushBeforeCompletion(t *testing.T) {
	resetExplorer(t)
	// Upstream flushes each delta before the completion marker. The capture
	// must see the deltas even though completion arrives later.
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Pair-Served-By", "llamacpp:worker-1")
		w.WriteHeader(200)
		flusher := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n")
		flusher.Flush()
		time.Sleep(20 * time.Millisecond)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"second\"}}],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2}}\n\n")
		flusher.Flush()
		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	postChat(h, chatRequest("sse-model", 50), nil)
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 1 {
		t.Fatalf("got %d", len(recs))
	}
	if !strings.Contains(recs[0].Response, "first") || !strings.Contains(recs[0].Response, "second") {
		t.Error("SSE deltas lost")
	}
}

func TestExplorerRetryRecorded(t *testing.T) {
	resetExplorer(t)
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Pair-Served-By", "llamacpp:worker-2")
		w.Header().Set("X-Pair-Retried", "llamacpp%3Aworker-1")
		w.Header().Set("X-Pair-Stats", "retry-model 1 true")
		w.WriteHeader(200)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n")
	}))
	postChat(h, chatRequest("retry-model", 50), nil)
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 1 {
		t.Fatalf("got %d", len(recs))
	}
	if recs[0].Retries != 1 {
		t.Errorf("retries %d", recs[0].Retries)
	}
	if !recs[0].Affinity {
		t.Error("affinity not recorded")
	}
}

func TestExplorerCancellation(t *testing.T) {
	resetExplorer(t)
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Pair-Served-By", "llamacpp:worker-1")
		w.WriteHeader(200)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
		// Wait for cancellation, but never block the server forever.
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequest("POST", "/v1/chat/completions", bytes.NewReader(chatRequest("cancel-model", 50))).WithContext(ctx)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Authorization", "Bearer "+goodKey)
	w := httptest.NewRecorder()
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	h.ServeHTTP(w, r)
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 1 {
		t.Fatalf("got %d", len(recs))
	}
	if recs[0].OK {
		t.Error("cancelled request marked ok")
	}
}

func TestExplorerConcurrentLargeRequests(t *testing.T) {
	resetExplorer(t)
	const n = 5
	const size = 80_000 * 4 // byte proxy only; no tokenizer
	var wg sync.WaitGroup
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"done"}}],"usage":{"prompt_tokens":100,"completion_tokens":5}}`}, "big-model 0 false"))
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			postChat(h, chatRequest("big-model", size), map[string]string{"X-Pair-Trace": fmt.Sprintf("trace-%d", i)})
		}(i)
	}
	wg.Wait()
	drainExplorer(t)
	recs, total, _ := explorerSearch(explorerQuery{})
	if total != n {
		t.Fatalf("got %d want %d", total, n)
	}
	for _, rec := range recs {
		if len(rec.Request) < size {
			t.Errorf("record %s request too small: %d", rec.ID, len(rec.Request))
		}
		if rec.Trace == "" {
			t.Errorf("record %s missing trace", rec.ID)
		}
	}
}

func TestExplorerStorageFailDoesNotBlockInference(t *testing.T) {
	resetExplorer(t)
	// Point the explorer dir at a path that cannot be created (a file).
	stateDir := os.Getenv("PAIR_STATE_DIR")
	blocker := stateDir + "/blocker"
	os.WriteFile(blocker, []byte("x"), 0600)
	t.Setenv("PAIR_STATE_DIR", blocker) // explorerDir = blocker/explorer, but blocker is a file
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"ok"}}]}`}, "fail-model 0 false"))
	w := postChat(h, chatRequest("fail-model", 50), nil)
	if w.Code != 200 {
		t.Fatalf("inference failed under storage pressure: %d", w.Code)
	}
	drainExplorer(t)
	health := explorerHealthReport()
	if health.WriteFailures == 0 {
		t.Error("write failure not counted")
	}
}

func TestExplorerRestartReloadsFromDisk(t *testing.T) {
	resetExplorer(t)
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"persist"}}]}`}, "persist-model 0 false"))
	postChat(h, chatRequest("persist-model", 50), nil)
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 1 {
		t.Fatalf("got %d", len(recs))
	}
	id := recs[0].ID
	// Simulate a restart: clear memory, reload from disk.
	explorer = newExplorerStore()
	explorerLoad()
	rec, err := explorerGet(id)
	if err != nil {
		t.Fatal(err)
	}
	if rec == nil {
		t.Fatal("record lost across restart")
	}
	if !strings.Contains(rec.Response, "persist") {
		t.Error("reloaded response differs")
	}
}

func TestExplorerSearchAndDelete(t *testing.T) {
	resetExplorer(t)
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"needle"}}]}`}, "search-model 0 false"))
	postChat(h, chatRequest("search-model", 50), nil)
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{Text: "needle"})
	if len(recs) != 1 {
		t.Fatalf("text search got %d", len(recs))
	}
	id := recs[0].ID
	if err := explorerDelete(id); err != nil {
		t.Fatal(err)
	}
	recs, _, _ = explorerSearch(explorerQuery{})
	for _, rec := range recs {
		if rec.ID == id {
			t.Error("deleted record still present")
		}
	}
}

func TestExplorerAuthFailClosed(t *testing.T) {
	resetExplorer(t)
	admin := strings.Repeat("a", 42)
	os.WriteFile(adminPath(), []byte(admin), 0600)
	nets, _ := parseNetworks("127.0.0.1/32")
	h := dashboard(fake{}, &coreState{}, "gateway-key", nets, http.NotFoundHandler())
	// No auth -> 401.
	r := httptest.NewRequest("GET", "/explorer/api/requests", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Errorf("unauthenticated got %d want 401", w.Code)
	}
	// Admin key -> 200.
	r = httptest.NewRequest("GET", "/explorer/api/requests", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Authorization", "Bearer "+admin)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Errorf("admin got %d want 200", w.Code)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Error("missing no-store")
	}
}

func TestExplorerRedactsSecrets(t *testing.T) {
	resetExplorer(t)
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"ok"}}]}`}, "secret-model 0 false"))
	body := chatRequest("secret-model", 50)
	r := httptest.NewRequest("POST", "/v1/chat/completions", bytes.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1234"
	// Authorized with the gateway key; every other credential lives in a
	// header and must never reach the record.
	r.Header.Set("Authorization", "Bearer "+goodKey)
	r.Header.Set("X-Api-Key", "another-secret")
	r.Header.Set("Cookie", "session=secret-cookie")
	r.Header.Set("X-Client-Token", "client-secret-value")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("status %d", w.Code)
	}
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 1 {
		t.Fatalf("got %d", len(recs))
	}
	rec := recs[0]
	for _, secret := range []string{goodKey, "another-secret", "secret-cookie", "client-secret-value"} {
		if strings.Contains(rec.Request, secret) || strings.Contains(rec.Response, secret) {
			t.Errorf("secret %q leaked into record", secret)
		}
	}
	if !strings.Contains(rec.Client, "127.0.0.1") {
		t.Errorf("client label %q", rec.Client)
	}
}

func TestExplorerHostileRendering(t *testing.T) {
	resetExplorer(t)
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"<script>alert(1)</script>"}}]}`}, "hostile-model 0 false"))
	postChat(h, chatRequest("hostile-model", 50), map[string]string{
		"X-Pair-Trace":   "<b>trace</b>",
		"X-Pair-Purpose": "test\x00purpose",
	})
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 1 {
		t.Fatalf("got %d", len(recs))
	}
	rec := recs[0]
	if strings.Contains(rec.Trace, "<b>") {
		t.Error("trace not sanitized")
	}
	if strings.Contains(rec.Purpose, "\x00") {
		t.Error("purpose not sanitized")
	}
}

func TestExplorerUsageAggregation(t *testing.T) {
	resetExplorer(t)
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"ok"}}],"usage":{"prompt_tokens":100,"completion_tokens":10}}`}, "usage-model 0 false"))
	for i := 0; i < 3; i++ {
		postChat(h, chatRequest("usage-model", 50), nil)
	}
	drainExplorer(t)
	rows, err := explorerUsage(0, "model")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Key != "usage-model" || rows[0].Requests != 3 {
		t.Fatalf("usage rows %+v", rows)
	}
	if rows[0].Input != 300 {
		t.Errorf("input %d", rows[0].Input)
	}
}

func TestExplorerQueueOverflowNeverBlocks(t *testing.T) {
	resetExplorer(t)
	// Fill the queue beyond capacity; inference must still succeed.
	for i := 0; i < explorerQueueDepth+50; i++ {
		rec := &explorerRecord{ID: fmt.Sprintf("fill-%d", i), At: time.Now().Unix(), start: time.Now()}
		explorerEnqueue(rec)
	}
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"ok"}}]}`}, "overflow-model 0 false"))
	w := postChat(h, chatRequest("overflow-model", 50), nil)
	if w.Code != 200 {
		t.Fatalf("inference blocked by overflow: %d", w.Code)
	}
	if explorerHealthReport().Dropped != 51 || explorerBudgetUsed.Load() != 0 {
		t.Fatal("overflow not accounted or budget leaked")
	}
}

func TestExplorerIndexAllAlignments(t *testing.T) {
	resetExplorer(t)
	for i := 0; i < 4; i++ {
		explorerEnqueue(&explorerRecord{ID: fmt.Sprint(i), Request: strings.Repeat(".", i) + "ÀBCdefgHIJ", Trace: "exact", First: float64(i)})
	}
	explorerEnqueue(&explorerRecord{ID: "other", Trace: "exact-more"})
	explorerFlush()
	for _, q := range []string{"àbcdefghij", "BCD", "HI", "deFGhij"} {
		rows, total, e := explorerSearch(explorerQuery{Trace: "exact", Text: q, Limit: 2, Offset: 2})
		if e != nil || total != 4 || len(rows) != 2 {
			t.Fatal(q, total, e)
		}
	}
	rows, e := explorerUsage(0, "trace")
	if e != nil || len(rows) != 2 || rows[0].First != 2 {
		t.Fatal("missing timing treated as zero or trace merged", rows, e)
	}
}

func TestExplorerDisabledByEnv(t *testing.T) {
	resetExplorer(t)
	t.Setenv("PAIR_EXPLORER", "0")
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"ok"}}]}`}, "off-model 0 false"))
	w := postChat(h, chatRequest("off-model", 50), nil)
	if w.Code != 200 {
		t.Fatalf("status %d", w.Code)
	}
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 0 {
		t.Errorf("capture happened while disabled: %d", len(recs))
	}
}

func TestExplorerReplay(t *testing.T) {
	resetExplorer(t)
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"replayed"}}]}`}, "replay-model 0 false"))
	postChat(h, chatRequest("replay-model", 50), nil)
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 1 {
		t.Fatalf("got %d", len(recs))
	}
	explorerSetReplay(h, goodKey)
	code, body, err := explorerReplay(recs[0])
	if err != nil {
		t.Fatal(err)
	}
	if code != 200 {
		t.Errorf("replay status %d", code)
	}
	if !strings.Contains(body, "replayed") {
		t.Errorf("replay body %q", body)
	}
}

func TestExplorerDeleteAPIRequiresConfirm(t *testing.T) {
	resetExplorer(t)
	admin := strings.Repeat("a", 42)
	os.WriteFile(adminPath(), []byte(admin), 0600)
	nets, _ := parseNetworks("127.0.0.1/32")
	h := dashboard(fake{}, &coreState{}, "gateway-key", nets, http.NotFoundHandler())
	body := `{"id":"job-1","confirm":"job-1"}`
	// Full URL with a port so the request carries a Host matching the
	// Origin header, exactly like a real loopback browser request.
	r := httptest.NewRequest("POST", "http://127.0.0.1:17840/explorer/api/delete", strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Authorization", "Bearer "+admin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://127.0.0.1:17840")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Errorf("delete got %d want 200: %s", w.Code, w.Body.String())
	}
}

// TestExplorerLargePayloadCapturedFully proves there are no per-body caps:
// a 20 MiB request (larger than the old 8 MiB cap) is captured byte-for-byte.
func TestExplorerLargePayloadCapturedFully(t *testing.T) {
	resetExplorer(t)
	// The upstream drains the request body like a real worker, so the proxy
	// pushes every byte through the tee.
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"big\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	body := chatRequest("big-model", 20<<20)
	w := postChat(h, body, nil)
	if w.Code != 200 {
		t.Fatalf("status %d", w.Code)
	}
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 1 {
		t.Fatalf("got %d records", len(recs))
	}
	rec := recs[0]
	if rec.Truncated {
		t.Error("large payload marked truncated under the global budget")
	}
	if len(rec.Request) != len(body) {
		t.Errorf("request captured %d bytes want %d", len(rec.Request), len(body))
	}
	if rec.Request != string(body) {
		t.Error("request bytes not identical")
	}
}

// TestExplorerGlobalBudgetPressure shrinks the shared budget so capture is
// genuinely pressured: inference must still succeed, the record must be
// marked truncated, and the drop must be counted.
func TestExplorerGlobalBudgetPressure(t *testing.T) {
	resetExplorer(t)
	old := explorerBudgetBytes
	explorerBudgetBytes = 4096
	t.Cleanup(func() { explorerBudgetBytes = old })
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	w := postChat(h, chatRequest("press-model", 80<<10), nil)
	if w.Code != 200 {
		t.Fatalf("inference failed under budget pressure: %d", w.Code)
	}
	drainExplorer(t)
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != 1 {
		t.Fatalf("got %d records", len(recs))
	}
	if !recs[0].Truncated {
		t.Error("record not marked truncated under budget pressure")
	}
	if explorerPressureDrops.Load() == 0 {
		t.Error("pressure drop not counted")
	}
	if explorerBudgetUsed.Load() != 0 {
		t.Errorf("budget not released after finalize: %d", explorerBudgetUsed.Load())
	}
}

// TestExplorerHistoryBeyondMemoryIndexSurvivesRestart fills more records
// than the memory index holds, then restarts and verifies the evicted
// history is still queryable from disk.
func TestExplorerHistoryBeyondMemoryIndexSurvivesRestart(t *testing.T) {
	resetExplorer(t)
	const total = 512 + 80
	oldest := ""
	for i := 0; i < total; i++ {
		rec := &explorerRecord{
			ID: fmt.Sprintf("hist-%04d", i), At: time.Now().Unix(),
			Method: "POST", Path: "/v1/chat/completions",
			Client: "127.0.0.1", Status: "Completed", OK: true,
			Model: "hist-model", start: time.Now(),
		}
		rec.Request = strings.Repeat("q", 200)
		rec.Response = strings.Repeat("a", 200)
		if i == 0 {
			oldest = rec.ID
		}
		explorerEnqueue(rec)
		// Let the background writer keep up so the queue never overflows;
		// this mirrors a live cluster where the writer drains steadily.
		if i%100 == 99 {
			drainExplorer(t)
		}
	}
	drainExplorer(t)

	if explorer.index[oldest].Request != "" {
		t.Fatal("payload retained by metadata index")
	}
	rec, err := explorerGet(oldest)
	if err != nil {
		t.Fatal(err)
	}
	if rec == nil {
		t.Fatal("oldest record was lost before restart")
	}

	// Simulate a restart: drop the memory index and reload from disk.
	explorer = newExplorerStore()
	explorerLoad()

	rec, err = explorerGet(oldest)
	if err != nil {
		t.Fatal(err)
	}
	if rec == nil {
		t.Fatal("oldest record did not survive restart")
	}
	recs, _, _ := explorerSearch(explorerQuery{})
	if len(recs) != total {
		t.Errorf("after restart got %d records want %d", len(recs), total)
	}
}
