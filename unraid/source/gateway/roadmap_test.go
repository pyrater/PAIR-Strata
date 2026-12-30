// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRoadmapThreeStreams(t *testing.T) {
	admin := loginTest(t)
	started := make(chan string, 3)
	resume := make(chan struct{})
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Pair-Job")
		if len(id) != 32 || id == "spoof" || r.Header.Get("Authorization") != "" {
			t.Error("bad worker headers")
		}
		started <- "gw-" + id
		select {
		case <-r.Context().Done():
			return
		case <-resume:
		}
		w.Header().Set("X-Pair-Served-By", "final")
		w.Header().Set("X-Pair-Engine", "basalt")
		w.Header().Set("X-Pair-Stats", "hash 1 true")
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"private"}}],"usage":{"prompt_tokens":33,"completion_tokens":12},"timings":{"decode_tps":45,"prefill_tps":350}}`)
		fmt.Fprintln(w, "data: [DONE]")
	}))
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"qwen"}`))
			r.RemoteAddr = "127.0.0.1:1234"
			r.Header.Set("Authorization", "Bearer "+goodKey)
			r.Header.Set("X-Pair-Job", "spoof")
			h.ServeHTTP(httptest.NewRecorder(), r)
		})
	}
	ids := []string{}
	for range 3 {
		select {
		case id := <-started:
			ids = append(ids, id)
		case <-time.After(5 * time.Second):
			close(resume)
			t.Fatal("not concurrent")
		}
	}
	cancel := func(key, id, confirm string) int {
		nets, _ := parseNetworks("127.0.0.1/32")
		r := httptest.NewRequest("POST", "http://127.0.0.1:17840/manage", strings.NewReader(fmt.Sprintf(`{"action":"cancel-job","node":%q,"confirm":%q}`, id, confirm)))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Origin", "http://127.0.0.1:17840")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		manage(w, r, fake{}, nets, goodKey)
		return w.Code
	}
	if cancel(goodKey, ids[0], ids[0]) != 401 || cancel(admin, ids[0], ids[1]) != 409 || cancel(admin, ids[0], ids[0]) != 200 || cancel(admin, ids[0], ids[0]) != 409 {
		t.Error("cancellation isolation")
	}
	close(resume)
	wg.Wait()
	for _, id := range ids[1:] {
		x := row{"id": json.RawMessage(fmt.Sprintf("%q", id))}
		addJobStats(x)
		var v jobStats
		if json.Unmarshal(x["stats"], &v) != nil || v.Worker != "final#basalt" || v.Input != 33 || v.Output != 12 || v.Prefill != 350 || v.Decode != 45 || v.First <= 0 || v.Retries != 1 || !v.Affinity || x["cancellable"] != nil || strings.Contains(string(x["stats"]), "private") {
			t.Error(string(x["stats"]))
		}
	}
}
func TestRoadmapOversize(t *testing.T) {
	_, h := newTestGateway(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("dispatched") }))
	r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("Authorization", "Bearer "+goodKey)
	r.ContentLength = 32<<20 + 1
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 413 {
		t.Fatal(w.Code)
	}
}
func TestRoadmapTelemetry(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	const node = `{"hostUuid":"test","identityVerification":"pinned","info":{"telemetryValid":true,"GPUs":[{"vram_bytes":100,"vram_used_bytes":50,"utilization_percent":0}]}}`
	perf.Lock()
	old := perf.Buckets
	perf.Buckets = make(map[int64]map[string]*totals)
	perf.Unlock()
	defer func() { perf.Buckets = old }()
	sampleCluster(testInventory(`{"nodes":[`+node+","+node+"]}"), true)
	sampleCluster(testInventory(`{"nodes":[`+strings.Replace(node, `,"utilization_percent":0`, "", 1)+"]}"), true)
	for _, g := range perf.Buckets {
		if g["test"].Samples != 1 || g["test"].VRAM != 50 {
			t.Fatal("invalid telemetry")
		}
	}
	if len(perf.Buckets) != 1 {
		t.Fatal("zero dropped")
	}
	ctx, finish := trackJob(context.Background())
	finish()
	if ctx.Err() == nil {
		t.Fatal("job leak")
	}
}
