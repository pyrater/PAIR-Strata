// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVerifiedRates(t *testing.T) {
	rateMu.Lock()
	delete(historyByWorker, "final-worker")
	rateMu.Unlock()
	body := ""
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Pair-Trace") != "1" {
			t.Error("missing trace")
		}
		w.Header().Set("X-Pair-Served-By", "final-worker")
		if strings.HasPrefix(body, "data:") {
			w.Header().Set("Content-Type", "text/event-stream")
		}
		fmt.Fprint(w, body)
	}))
	send := func(s string) {
		body = s
		r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader("{}"))
		r.RemoteAddr = "127.0.0.1:22"
		r.Header.Set("X-Api-Key", goodKey)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != s || w.Header().Get("X-Pair-Served-By") != "" {
			t.Fatal(w.Code, w.Header())
		}
	}
	send(`{"timings":{"prompt_per_second":150,"predicted_per_second":50}}`)
	send("data: " + `{"usage":{"timings":{"prompt_n":10,"prompt_ms":200,"predicted_n":8,"predicted_ms":100}}}` + "\n\ndata: [DONE]\n\n")
	send("data: " + `{"timings":{"prompt_per_second":800}}` + "\n")
	send(`{"error":{"message":"failed"},"timings":{"prompt_per_second":800}}`)
	a := averages()["final-worker"]
	if a.N != 2 || a.Prefill != 100 || a.Decode != 65 {
		t.Fatal(a)
	}
	for i := 0; i < 20; i++ {
		send(`{"timings":{"decode_tps":66}}`)
	}
	a = averages()["final-worker"]
	if a.P != 0 || a.N != 20 || a.Decode != 66 {
		t.Fatal(a)
	}
}
func TestResumeRequest(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PAIR_STATE_DIR", dir)
	key := strings.Repeat("a", 40)
	os.WriteFile(adminPath(), []byte(key), 0600)
	sess := strings.Repeat("s", 36)
	os.WriteFile(filepath.Join(dir, "worker-pauses.json"), []byte(fmt.Sprintf(`{"valid":{"state":"paused","expires":%d,"reported":%d,"progress":{"session":"%s"}}}`, time.Now().Unix()+180, time.Now().Unix(), sess)), 0600)
	nets, _ := parseNetworks("127.0.0.0/8")
	for _, c := range []struct {
		key, session string
		code         int
	}{{"bad", sess, 401}, {key, "old", 409}, {key, sess, 202}} {
		r := httptest.NewRequest("POST", "http://localhost:17840/manage", strings.NewReader(fmt.Sprintf(`{"action":"resume","node":"valid","confirm":"%s"}`, c.session)))
		r.RemoteAddr = "127.0.0.1:1000"
		r.Header.Set("Authorization", "Bearer "+c.key)
		r.Header.Set("Origin", "http://localhost:17840")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		manage(w, r, &testPeer{}, nets, "inference")
		if w.Code != c.code {
			t.Fatal(w.Code, w.Body.String())
		}
		if workerPauses()["valid"].State != "paused" {
			t.Fatal("early unblock")
		}
	}
}

func TestWorkerOutcome(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	h := http.Header{}
	h.Set("X-Pair-Retried", "slow%23basalt,other")
	h.Set("X-Pair-Served-By", "winner")
	res := &http.Response{Request: r, Header: h, StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{}]}`))}
	observeResponse(res)
	if h.Get("X-Pair-Retried") != "" {
		t.Fatal("internal header leaked")
	}
	io.ReadAll(res.Body)
	res.Body.Close()
	a := results()
	if a["slow#basalt"].Worker != "winner" || a["other"].Status != "Retried on" || a["winner"].Status != "Completed without timing data" {
		t.Fatal(a)
	}
}
