// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricsStreamRetry80K(t *testing.T) {
	resetExplorer(t)
	t.Setenv("PAIR_UNIFIED", "1")
	t.Setenv("PAIR_BUFFER_CHAT", "1")
	const stream = `data: {"model":"served-v2","choices":[{"delta":{"content":"ok"}}]}

data: {"usage":{"prompt_tokens":80000,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":64000}},"timings":{"queue_ms":0.125,"prompt_per_second":700,"predicted_per_second":40},"generation_settings":{"n_ctx":131072}}

data: [DONE]

`
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string
			Stream   bool
			Messages []struct{ Content string }
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "alias-target" || !body.Stream || len(body.Messages) != 1 || len(body.Messages[0].Content) != 320000 {
			t.Error("unexpected request rewrite")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Pair-Served-By", "llamacpp:second")
		w.Header().Set("X-Pair-Retried", "llamacpp%3Afirst")
		w.Header().Set("X-Pair-Stats", strings.Repeat("a", 64)+" 1 true")
		io.WriteString(w, stream)
	}))
	body := `{"stream":true,"model":"pair/strata/alias-target","messages":[{"role":"user","content":"` + strings.Repeat("word", 80000) + `"}]}`
	w := postChat(h, []byte(body), nil)
	if w.Code != 200 || w.Body.String() != stream {
		t.Fatalf("stream changed: %d %.100s", w.Code, w.Body.String())
	}
	drainExplorer(t)
	rows, n, err := explorerSearch(explorerQuery{})
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	r := rows[0]
	if r.Model != "alias-target" || r.Input != 80000 || r.Output != 2 || r.Cached == nil || *r.Cached != 64000 || r.First <= 0 || r.TTFB <= 0 || r.Duration < r.First || r.Prefill != 700 || r.Decode != 40 {
		t.Fatal("legacy metrics missing")
	}
	raw, _ := json.Marshal(rows[0])
	var got struct {
		RequestedModel, ActualModel, RouteReason string
		ContextCapacity                          int
		QueueWait                                float64
		Attempts                                 []struct {
			Worker, Status, Reason, Error string
			Duration                      *float64
		}
	}
	if json.Unmarshal(raw, &got) != nil || got.RequestedModel != "pair/strata/alias-target" || got.ActualModel != "served-v2" || got.ContextCapacity != 131072 || got.QueueWait != .000125 || !strings.Contains(got.RouteReason, "affinity") ||
		len(got.Attempts) != 2 || got.Attempts[0].Worker != "llamacpp:first" || got.Attempts[0].Status != "Retried" || got.Attempts[0].Duration != nil || got.Attempts[1].Worker != "second" || got.Attempts[1].Status != r.Status {
		t.Fatalf("diagnostics: %+v", got)
	}
	for _, model := range []string{"pair/strata/alias-target", "served-v2"} {
		if _, count, err := explorerSearch(explorerQuery{Model: model, MetaOnly: true}); count != 1 || err != nil {
			t.Fatal("model filter", model, count, err)
		}
	}
	t.Logf("input=%d cached=%d first=%gs ttfb=%gs duration=%gs diagnostics=%+v", r.Input, *r.Cached, r.First, r.TTFB, r.Duration, got)
}

func TestMetricsUnknownAndError(t *testing.T) {
	resetExplorer(t)
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"partial"}}]}`, `{"error":{"message":"private-detail"}}`}, strings.Repeat("a", 64)+" 0 false"))
	postChat(h, chatRequest("requested", 10), nil)
	drainExplorer(t)
	rows, n, err := explorerSearch(explorerQuery{MetaOnly: true})
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	b, _ := json.Marshal(rows[0])
	var fields map[string]any
	json.Unmarshal(b, &fields)
	if fields["errorDetail"] != "Engine error" || fields["requestedModel"] != "requested" || fields["actualModel"] != nil || fields["queueWait"] != nil || fields["contextCapacity"] != nil || strings.Contains(string(b), "private-detail") {
		t.Fatal(string(b))
	}
}

func TestMetricsJSON(t *testing.T) {
	resetExplorer(t)
	t.Setenv("PAIR_UNIFIED", "1")
	const reply = `{"model":"actual","usage":{"queue_time":0},"timings":{"queue_ms":null,"total_ms":0.05}}`
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("X-Pair-Served-By", "single")
		io.WriteString(w, reply)
	}))
	if w := postChat(h, chatRequest("requested", 100), nil); w.Code != 200 || w.Body.String() != reply {
		t.Fatal("changed JSON")
	}
	drainExplorer(t)
	explorer = newExplorerStore()
	explorerLoad()
	rows, n, err := explorerSearch(explorerQuery{MetaOnly: true})
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	r := rows[0]
	if r.RequestedModel != "requested" || r.ActualModel != "actual" || r.QueueWait == nil || *r.QueueWait != 0 || r.QueueSource != "usage.queue_time" || r.First != 0 || len(r.Attempts) != 1 || r.Attempts[0].Duration == nil || *r.Attempts[0].Duration != .00005 {
		t.Fatal(r.requestDiagnostics)
	}
}

func TestMetricsHistory(t *testing.T) {
	resetExplorer(t)
	for _, r := range []*explorerRecord{
		{ID: "x", Started: 1, At: 1, Client: "alice", Worker: "a", Model: "m", Input: 9, Output: 1, Decode: 5, Duration: 3, Status: "Z", OK: true},
		{ID: "y", Started: 2, At: 2, Client: "bob", Worker: "b", Model: "n", Input: 3, Output: 5, Decode: 1, Duration: 8, Status: "B", OK: true},
		{ID: "z", Started: 3, At: 3, Client: "cat", Worker: "c", Model: "n", Input: 6, Output: 4, Decode: 9, Duration: 2, Status: "A"},
	} {
		explorer.index[r.ID] = r
	}
	search := func(query, filters string, code int, want string, total int) {
		t.Helper()
		w := httptest.NewRecorder()
		explorerList(w, httptest.NewRequest("POST", "/explorer/api/search?range=all&limit=1&"+query, strings.NewReader(filters)))
		var page struct {
			Total    int
			Requests []explorerRecord
		}
		if w.Code != code || code == 200 && (json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Total != total || len(page.Requests) != 1 || page.Requests[0].ID != want) {
			t.Errorf("%s %s: %d %.180s", query, filters, w.Code, w.Body.String())
		}
	}
	for key, order := range map[string]string{"at": "xyz", "client": "xyz", "worker": "xyz", "input": "yzx", "output": "xzy", "decode": "yxz", "duration": "zxy", "status": "zyx"} {
		search("", `{"sort":"`+key+`","order":"asc"}`, 200, order[:1], 3)
		search("offset=1", `{"sort":"`+key+`","order":"desc"}`, 200, order[1:2], 3)
		search("", `{"sort":"`+key+`","order":"desc"}`, 200, order[2:], 3)
	}
	search("status=ok", `{"model":"n"}`, 200, "y", 1)
	search("", `{"clientId":"alice"}`, 200, "x", 1)
	search("", `{"worker":"b"}`, 200, "y", 1)
	search("", `{"sort":"request"}`, 400, "", 0)
	search("", `{"order":"bad"}`, 400, "", 0)
}
